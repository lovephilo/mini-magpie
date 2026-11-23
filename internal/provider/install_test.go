package provider

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/testenv"
)

func TestInstallCLIFails(t *testing.T) {
	claudeHome(t)
	oldRun := runInstaller
	runInstaller = func(ctx context.Context, c agentCLI) ([]byte, error) {
		return []byte("downloading…\n\x1b[0;31mError: Failed to download\x1b[0m\n"), errors.New("exit status 1")
	}
	t.Cleanup(func() { runInstaller = oldRun })

	c := agentCLI{Name: "Demo CLI", find: func() string { return "" }, sh: "curl -fsSL https://example.com/install.sh | bash"}
	err := installCLI(context.Background(), c)
	if err == nil || !strings.Contains(err.Error(), "Error: Failed to download") || !strings.Contains(err.Error(), "install it yourself") {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallCLICanceled(t *testing.T) {
	claudeHome(t)
	stopped := make(chan struct{})
	oldRun := runInstaller
	runInstaller = func(ctx context.Context, c agentCLI) ([]byte, error) {
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}
	t.Cleanup(func() { runInstaller = oldRun })

	ctx, cancel := context.WithCancel(context.Background())
	c := agentCLI{Name: "Demo CLI", find: func() string { return "" }, sh: "curl -fsSL https://example.com/install.sh | bash"}
	done := make(chan error, 1)
	go func() { done <- installCLI(ctx, c) }()
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the installer went on")
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func waitPast(t *testing.T, id, state string) SignInState {
	t.Helper()
	for end := time.Now().Add(signInDeadline); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if st, _ := SignInStatus(id); st.State != state {
			return st
		}
	}
	t.Fatalf("still %s after %s", state, signInDeadline)
	return SignInState{}
}

func TestShellInstallerNeedsCurl(t *testing.T) {
	bin := t.TempDir()
	for _, p := range []string{"bash", "wget"} {
		testenv.Program(t, filepath.Join(bin, p), "#!/bin/sh\n")
	}
	t.Setenv("PATH", bin)
	if shellInstallerRuns() {
		t.Fatal("the shell installer runs with bash and wget, without curl")
	}
	testenv.Program(t, filepath.Join(bin, "curl"), "#!/bin/sh\n")
	if !shellInstallerRuns() {
		t.Fatal("the shell installer doesn't run with bash and curl")
	}
}
