package agent

// The Agents page offers the vendor's npm command for installing Pi. When
// Node.js is absent, the command installs it first.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/lovephilo/mini-magpie/internal/proc"
)

// InstallCmd is one way to install an agent's CLI.
type InstallCmd struct {
	// Via is what runs it: script (the vendor's installer, in a shell),
	// powershell (the vendor's installer, on Windows), brew or npm
	Via     string `json:"via"`
	Command string `json:"command"`
	// Node is how the command installs Node.js before npm, where none is
	// here: nvm (Linux), nvm-mac (a Mac, where nvm's installer wants the
	// Xcode Command Line Tools) or winget (Windows); "" when it doesn't
	Node string `json:"node,omitempty"`
	// Admin is npm's global folder, for an npm command run where only an
	// administrator can change it (Windows' Program Files); "" otherwise
	Admin string `json:"admin,omitempty"`
}

// Install is an agent not on this machine, and how to install it.
type Install struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Icon     string       `json:"icon,omitempty"`
	Commands []InstallCmd `json:"commands"`
	// Missing: the agent's settings are here but its CLI isn't (CLIMissing),
	// so it is listed on the Agents page and offered here again too
	Missing bool `json:"missing,omitempty"`
}

// installCommands is how to install the agent with the given id on goos:
// the npm package cliSpecs updates, after Node.js's own install when
// node is false; nil for one magpie knows no command for.
func installCommands(id, goos string, node bool) []InstallCmd {
	var out []InstallCmd
	if spec, ok := cliSpecs[id]; ok && len(spec.npm) > 0 {
		pkg := spec.npm[0]
		out = append(out, npmInstall(pkg, goos, node))
	}
	return out
}

// nvmVersion is the nvm release whose installer the commands fetch
// (github.com/nvm-sh/nvm/releases/latest).
const nvmVersion = "v0.40.8"

// npmInstall is the command installing pkg (what follows npm install -g:
// the package, with --allow-scripts for it when it has an install script
// it needs, which npm 12 runs only when asked) with npm on goos, with
// Node.js installed first when node is false.
//
// On a Mac or Linux: nvm's installer, then nvm.sh read into the shell the
// command runs in (the installer adds it to the profile, which only the
// terminals opened after read), its LTS Node, then npm. NVM_DIR is set
// and its folder made, as the installer would go by $XDG_CONFIG_HOME/nvm
// where that is set, and nvm.sh couldn't be found then. nvm's Node is the
// user's own, so the global install wants no sudo.
//
// On Windows, in PowerShell: winget's Node.js LTS, then PATH read again
// from the registry (the installer adds Node's folder there, not to this
// terminal), then npm.cmd — npm alone is npm.ps1 there, which PowerShell's
// default execution policy refuses to run. Each step is parted by ";", as
// Windows PowerShell 5.1 has no "&&".
func npmInstall(pkg, goos string, node bool) InstallCmd {
	plain := "npm install -g " + pkg
	switch {
	case node:
		return InstallCmd{Via: "npm", Command: plain}
	case goos == "windows":
		return InstallCmd{Via: "npm", Node: "winget", Command: "winget install -e --id OpenJS.NodeJS.LTS --accept-source-agreements --accept-package-agreements; " +
			"$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User'); " +
			"npm.cmd install -g " + pkg}
	}
	how := "nvm"
	if goos == "darwin" {
		how = "nvm-mac"
	}
	return InstallCmd{Via: "npm", Node: how, Command: `export NVM_DIR="$HOME/.nvm" && mkdir -p "$NVM_DIR" && ` +
		"t=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/nvm-sh/nvm/" + nvmVersion + `/install.sh -o "$t" && ` +
		`bash "$t" && . "$NVM_DIR/nvm.sh" && nvm install --lts && ` + plain}
}

// nodeHere says whether this machine has Node.js's npm: on PATH, in one
// of the folders a user's tools go in (nvm's, fnm's, mise's, volta's,
// Homebrew's, …) or, on Windows, in the PATH a terminal opened now has
// and in Node.js's installer's own folder.
func nodeHere() bool {
	if _, err := proc.Look("npm"); err == nil {
		return true
	}
	dirs := proc.UserBinDirs()
	if runtime.GOOS == "windows" {
		dirs = append(dirs, proc.SystemDirs(proc.LoginPath()...)...)
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			dirs = append(dirs, proc.SystemDirs(filepath.Join(pf, "nodejs"))...)
		}
	}
	return npmIn(dirs, runtime.GOOS)
}

// npmIn says whether one of dirs has npm in it: on Windows Node.js's
// npm.cmd, or mise's shim npm.exe (its default shim mode) or npm.cmd.
func npmIn(dirs []string, goos string) bool {
	names := []string{"npm"}
	if goos == "windows" {
		names = []string{"npm.cmd", "npm.exe"}
	}
	return slices.ContainsFunc(dirs, func(d string) bool {
		return d != "" && slices.ContainsFunc(names, func(n string) bool { return isFile(filepath.Join(d, n)) })
	})
}

// Installs lists the built-in agents magpie can offer to install here.
func Installs() []Install {
	home, _ := homes()
	node := nodeHere()
	out := installsOf(builtins(home), runtime.GOOS, node)
	if node && adminNPM {
		npmNeedsAdmin(out, npmGlobalPrefix())
	}
	return out
}

// npmNeedsAdmin marks the npm commands of out with prefix, npm's global
// folder, when it is one this user can't write in: Node.js's own under
// Program Files, where npm's prefix was left there (新v学员 on Discord),
// whose npm install -g fails with EPERM outside a terminal opened as
// administrator.
func npmNeedsAdmin(out []Install, prefix string) {
	if prefix == "" || canWrite(prefix) {
		return
	}
	for i := range out {
		for j := range out[i].Commands {
			if out[i].Commands[j].Via == "npm" {
				out[i].Commands[j].Admin = prefix
			}
		}
	}
}

var npmPrefixes memo

// npmGlobalPrefix is where npm install -g puts packages (npm prefix -g),
// "" when that isn't known.
func npmGlobalPrefix() string {
	npm, err := proc.Look("npm")
	if err != nil {
		pf := proc.SystemDirs(os.Getenv("ProgramFiles"))
		if len(pf) == 0 {
			return ""
		}
		npm = filepath.Join(pf[0], "nodejs", "npm.cmd")
		if !isFile(npm) {
			return ""
		}
	}
	return npmPrefixes.get(npm, "", time.Hour, 5*time.Minute, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := proc.CommandContext(ctx, npm, "prefix", "-g")
		cmd.Stdin = nil
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		p := strings.TrimSpace(string(out))
		if !filepath.IsAbs(p) {
			return "", errors.New("npm prefix -g: " + p)
		}
		return p, nil
	})
}

func installsOf(all []*Agent, goos string, node bool) []Install {
	out := []Install{}
	for _, a := range all {
		missing := a.CLIMissing()
		if a.Detected() && !missing {
			continue
		}
		cmds := installCommands(a.ID, goos, node)
		if len(cmds) == 0 {
			continue
		}
		out = append(out, Install{ID: a.ID, Name: a.Name, Icon: a.Icon, Commands: cmds, Missing: missing})
	}
	return out
}

// CLIMissing reports an agent whose settings exist but whose CLI cannot be
// found. Plugins and agents with their own detection are excluded.
func (a *Agent) CLIMissing() bool {
	if a.Plugin != "" || a.Bin == "" || a.detect != nil {
		return false
	}
	if len(installCommands(a.ID, runtime.GOOS, true)) == 0 {
		return false
	}
	if !a.Detected() {
		return false
	}
	held, known := a.cliHeld()
	return known && !held
}
