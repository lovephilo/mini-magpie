package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/gateway"
)

func TestPluginAgentRun(t *testing.T) {
	cliHome(t)
	const src = `
export const agent = {
  id: "kilo", name: "Kilo", bin: "kilo", config: "~/.config/kilo/kilo.jsonc", model: "model", prefix: "magpie/",
  launch: { env: { KILO_ENDPOINT: "{v1}", KILO_TOKEN: "{key}" }, model: "--model", args: { "--settings": "{config}" }, plain: ["--login"] },
};
export function connect({ gateway }) { return { "provider.magpie": { options: { baseURL: gateway.v1 } } }; }
`
	path, _ := installKiloAgent(t, src)
	t.Setenv("KILO_TOKEN", "users-own")
	var args, env []string
	var exit error
	oldExec, oldLook := startExec, startLook
	t.Cleanup(func() { startExec, startLook = oldExec, oldLook })
	real := filepath.Join(os.Getenv("HOME"), "bin", "kilo")
	startLook = func(bin string) (string, error) {
		if bin != "kilo" {
			t.Errorf("looked for %s, want kilo", bin)
		}
		return real, nil
	}
	startExec = func(path, name string, cmdArgs, cmdEnv []string) error {
		if path != real || name != "kilo" {
			t.Errorf("started %s as %s, want %s as kilo", path, name, real)
		}
		args, env = cmdArgs, cmdEnv
		return exit
	}
	if err := run([]string{"kilo", "a/m"}); err != nil {
		t.Fatal(err)
	}
	key := gateway.TokenFor("kilo")
	for _, c := range []struct{ input, want []string }{
		{nil, []string{"--model", "magpie/a/m"}},
		{[]string{"--help"}, []string{"--model", "magpie/a/m", "--help"}},
		{[]string{"-p", "hello", "--model=mine"}, []string{"-p", "hello", "--model=mine"}},
	} {
		if err := run(append([]string{"kilo", "run"}, c.input...)); err != nil {
			t.Fatal(err)
		}
		want := append([]string{"--settings", path}, c.want...)
		if !slices.Equal(args, want) || !slices.Contains(env, "KILO_ENDPOINT="+gateway.URL()+"/v1") ||
			!slices.Contains(env, "KILO_TOKEN="+key) || slices.Contains(env, "KILO_TOKEN=users-own") {
			t.Fatalf("magpie kilo run %v: got args %v with wrong environment or order, want %v", c.input, args, want)
		}
	}
	out, err := runOut(t, "kilo", "env")
	for _, want := range []string{"KILO_TOKEN=" + key, "settings=" + path, "model=magpie/a/m"} {
		if err != nil || !strings.Contains(out, want+"\n") {
			t.Fatalf("kilo env: %v %q", err, out)
		}
	}
	out, err = runOut(t, "kilo", "--help")
	if err != nil || !strings.Contains(out, "magpie kilo run [args…]") {
		t.Fatalf("kilo --help: %v %q", err, out)
	}
	if _, err := runOut(t, "kilo", "env", "unexpected"); err == nil {
		t.Fatal("kilo env accepted a value")
	}

	if err := run([]string{"kilo", "run", "--login"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args, []string{"--login"}) || !slices.Contains(env, "KILO_TOKEN=users-own") {
		t.Fatalf("plain launch added gateway settings: %v", args)
	}
	if err := run([]string{"kilo", "default"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"kilo", "run", "-p", "hello"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args, []string{"-p", "hello"}) || !slices.Contains(env, "KILO_TOKEN=users-own") {
		t.Fatalf("launch after disconnect added gateway settings: %v", args)
	}
	if out, err := runOut(t, "kilo", "env"); err != nil || out != "" {
		t.Fatalf("kilo env after disconnect: %v %q", err, out)
	}
	exit = exitError{code: 3}
	var ee exitError
	if err := run([]string{"kilo", "run"}); !errors.As(err, &ee) || ee.code != 3 {
		t.Fatalf("agent exit code: %v", err)
	}
	startLook = func(string) (string, error) { return "", os.ErrNotExist }
	if err := run([]string{"kilo", "run"}); err == nil || !strings.Contains(err.Error(), "isn't installed") {
		t.Fatalf("missing agent binary: %v", err)
	}
}
