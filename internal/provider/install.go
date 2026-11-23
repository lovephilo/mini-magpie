package provider

// Some provider plugins sign in through their vendor's CLI. The sign-in
// flow installs the CLI first when it is missing.

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/netproxy"
	"github.com/lovephilo/mini-magpie/internal/proc"
)

// agentCLI describes a plugin's required CLI and its installer. native
// can install without a shell, and manual can name a command to retry
// after a failed install.
type agentCLI struct {
	Name   string
	find   func() string
	sh     string
	native func(ctx context.Context) error
	manual string
}

// installTimeout bounds an installer: they download a few hundred MB at most.
var installTimeout = 10 * time.Minute

// runInstaller runs a vendor's installer; a var so tests can fake it.
var runInstaller = func(ctx context.Context, c agentCLI) ([]byte, error) {
	if c.native != nil && (c.sh == "" || !shellInstallerRuns()) {
		return nil, c.native(ctx)
	}
	cmd := proc.CommandContext(ctx, "bash", "-c", c.sh)
	cmd.Dir, _ = os.UserHomeDir()
	cmd.Env = netproxy.Env(nil)
	// nothing more on stdin: an installer that would ask something takes
	// its default
	return cmd.CombinedOutput()
}

// shellInstallerRuns is whether a vendor's `curl … | bash` can run here:
// bash, and curl, which every one-liner (and the scripts behind them)
// downloads with. magpie's Docker image had none of them, and the install
// failed there with "exec: bash: not found". Since 7bfe3137 it has bash and
// busybox's wget but still no curl, and the one-liner failed there too.
// Since #2834 it is Debian with bash and curl, and the CLIs the one-liners
// install find the loader and libraries they link. A var so tests can say
// there is none.
var shellInstallerRuns = func() bool {
	for _, p := range []string{"bash", "curl"} {
		if _, err := exec.LookPath(p); err != nil {
			return false
		}
	}
	return true
}

// installCLI installs c with its vendor's installer and makes sure magpie
// finds it afterwards.
func installCLI(ctx context.Context, c agentCLI) error {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	out, err := runInstaller(ctx, c)
	manual := c.sh
	if c.manual != "" {
		manual = c.manual
	}
	if ctx.Err() == context.Canceled {
		return ctx.Err()
	}
	// what counts is the CLI being there: an installer may end in a step
	// that wants a terminal — Devin's runs `devin setup`, whose sign-in
	// gives up without one — and fail after it installed everything
	if c.find() != "" {
		return nil
	}
	if err != nil {
		msg := lastLine(out)
		if msg == "" {
			msg = err.Error()
		}
		if manual == "" {
			return errorf("installing %s failed (%s); install it yourself, then sign in again", c.Name, msg)
		}
		return errorf("installing %s failed (%s); install it yourself with `%s`, then sign in again", c.Name, msg, manual)
	}
	if manual == "" {
		return errorf("the %s installer finished, but magpie can't find it; install it yourself, then sign in again", c.Name)
	}
	return errorf("the %s installer finished, but magpie can't find it; install it yourself with `%s`, then sign in again", c.Name, manual)
}

// lastLine is the last line of a command's output with something on it,
// without its colours.
func lastLine(out []byte) string {
	lines := strings.Split(ansi.ReplaceAllString(string(out), ""), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}
