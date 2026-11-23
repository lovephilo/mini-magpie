package tui

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/autostart"
	"github.com/lovephilo/mini-magpie/internal/daemon"
	"github.com/lovephilo/mini-magpie/internal/proc"
)

// On Linux with no desktop session, nothing opens magpie at login. As it
// quits having served the gateway with an agent connected, the terminal hands
// the gateway on:
// to magpie's service (magpie daemon), installed now where systemd runs it
// and the user never removed it, which starts it with the system or the
// user's login from then on; else to a `magpie serve` of its own, in the
// background until the system stops.

// keeper is what keepGateway asks and does; a var for the tests.
type keeper struct {
	goos        string
	autostartOn func() bool
	status      func() (daemon.Status, error)
	removed     func() bool
	start       func() error
	install     func() error
	linger      func() string
	background  func() (pid int, log string, err error)
}

var keep = keeper{
	goos:        runtime.GOOS,
	autostartOn: func() bool { return autostart.Enabled() != autostart.Off },
	status:      daemon.Get,
	removed:     daemon.Removed,
	start:       daemon.Start,
	install:     func() error { return daemon.Install(daemon.Options{}) },
	linger:      daemon.Linger,
	background:  serveInBackground,
}

// keepGateway hands the gateway on as the terminal quits having served it
// (see above), and is what to say of it.
func keepGateway(connected bool) string {
	k := keep
	if k.goos != "linux" || !connected {
		return gatewayGoneNote()
	}
	if k.autostartOn() {
		return atLoginNote()
	}
	st, err := k.status()
	switch {
	case err == nil && st.Installed:
		if err := k.start(); err == nil {
			return tr("magpie: the gateway goes on in magpie's service (magpie daemon status)")
		}
	case err == nil && !k.removed():
		if err := k.install(); err == nil {
			msg := tr("magpie: the gateway goes on in magpie's service, which now starts with this system or your login, so agents connected to magpie reach it with magpie tui closed; magpie daemon uninstall removes it")
			if l := k.linger(); l != "" {
				msg += " (" + l + ")"
			}
			return msg
		}
	}
	pid, log, err := k.background()
	if err != nil {
		return gatewayGoneNote() + " " + trf("(couldn't start magpie serve in the background: %s)", err.Error())
	}
	return trf("magpie: the gateway goes on in the background (magpie serve, pid %d, log %s) until this system stops", pid, log) +
		tr("; magpie daemon install starts it with the system")
}

// atLoginNote is said where magpie opens at login, so the terminal left
// the gateway to the app. On Linux that can be a package's own autostart
// entry on a server no desktop logs into,
// which nothing ever starts (#3756): the note says the switch that has the
// terminal hand the gateway on instead.
func atLoginNote() string {
	return gatewayGoneNote() + tr("; magpie opens at login and serves it then. Where no desktop logs in here, `magpie autostart off` has magpie tui hand it on as it quits")
}

// BackgroundLog is the log of a magpie serve that magpie tui left
// running as it quit (serveInBackground).
func BackgroundLog() string { return filepath.Join(appdir.Cache(), "serve.log") }

// serveInBackground starts `magpie serve` on its own, outliving this
// process and its terminal, its output in a log in magpie's cache.
func serveInBackground() (int, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, "", err
	}
	log := BackgroundLog()
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		return 0, "", err
	}
	f, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	cmd := proc.Command(exe, "serve")
	cmd.Stdout, cmd.Stderr = f, f
	detach(cmd)
	// reaped if it ends while this process runs: a released one stayed
	// <defunct> until it quit
	if err := proc.StartReaped(cmd); err != nil {
		return 0, "", err
	}
	return cmd.Process.Pid, log, nil
}

// connected says one of agents is connected to magpie.
func connected(agents []*agent.Agent) bool {
	for _, a := range agents {
		if a.Routed != nil && a.Routed() {
			return true
		}
	}
	return false
}
