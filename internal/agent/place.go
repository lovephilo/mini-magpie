package agent

import (
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/appdir"
	"github.com/lovephilo/mini-magpie/internal/gateway"
)

// place supplies config paths and the gateway address to agent adapters.
type place struct {
	home  string
	id    string              // the agent's id when not its own: its stash keys go under it
	spell func(string) string // a path under home as the agent names it; nil: as is
	sys   func(string) string // a path of the agent's system (/etc/…) as magpie opens it; nil: as is
	base  func() string       // the gateway's URL from the agent; nil: gateway.URL
	// cold: a stopped distro's, whose files can't be looked at without
	// starting it — an agent built there takes its files at their defaults
	cold bool
	// version is the agent's CLI's there, as the probe found it; "" when
	// not known (one on this machine is asked itself)
	version string
	// reach is a path under home as magpie can open it (distro.open): one
	// below a link the distro has is opened where the link leads; nil: as
	// is. unreached keeps the first path it couldn't tell the way to.
	reach     func(string) (string, error)
	unreached *error
	// chmod takes the group's and others' bits off a file under home, where
	// magpie's own mode doesn't hold (a distro's: see ownerOnly); nil: here
	chmod func(string) error
	// dir overrides the agent's default config folder.
	dir string
}

func here(home string) place { return place{home: home} }

// open is path, a path under the place's home, where magpie can open it:
// in a WSL distro, a folder that is a link there (~/.codex ->
// /mnt/c/Users/me/.codex, #4502) is opened where it leads, as nothing
// below it can be opened through \\wsl.localhost. A link the distro
// couldn't resolve leaves path as it is, and the place unreached.
func (p place) open(path string) string {
	if p.reach == nil {
		return path
	}
	o, err := p.reach(path)
	if err != nil {
		if p.unreached != nil && *p.unreached == nil {
			*p.unreached = err
		}
		return path
	}
	return o
}

// join is filepath.Join(home, elem...), opened where magpie can (open).
func (p place) join(elem ...string) string {
	return p.open(filepath.Join(append([]string{p.home}, elem...)...))
}

// getenv is this machine's variable for this machine's agent; "" for one
// in a distro, whose variables magpie can't read.
func (p place) getenv(k string) string {
	if p.spell != nil {
		return ""
	}
	return appdir.Getenv(k)
}

// exists is whether there is a file or folder at path, as an agent looks
// for the one it reads; false at a cold place.
func (p place) exists(path string) bool {
	if p.cold {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// isDir is isDir at the place; false at a cold one.
func (p place) isDir(path string) bool { return !p.cold && isDir(path) }

func (p place) gw() string {
	if p.base != nil {
		return p.base()
	}
	return gateway.URL()
}

func (p place) v1() string       { return p.gw() + "/v1" }
func (p place) codexURL() string { return p.gw() + gateway.CodexPath }

// host is the gateway's host as the agent reaches it.
func (p place) host() string {
	if p.base == nil {
		return "127.0.0.1"
	}
	h, _, err := net.SplitHostPort(strings.TrimPrefix(p.base(), "http://"))
	if err != nil {
		return "127.0.0.1"
	}
	return h
}

// native is a path under home as the agent names it in its config.
func (p place) native(path string) string {
	if p.spell == nil {
		return path
	}
	return p.spell(path)
}

// key is a stash key of this machine's agent ("codex.model") as this
// place's agent's.
func (p place) key(k string) string {
	if p.id == "" {
		return k
	}
	_, rest, _ := strings.Cut(k, ".")
	return p.id + "." + rest
}

// ListsFor identifies the catalog an agent reads. Older profiles can share one.
func (a *Agent) ListsFor() string {
	id, _, _ := strings.Cut(a.ID, "@wsl:")
	// a named omp profile (omp#work) shares omp's lists: it is another
	// omp, not another agent with a catalog of its own
	id, _, _ = strings.Cut(id, "#")
	return id
}
