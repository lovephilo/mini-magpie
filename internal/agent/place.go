package agent

import (
	"path/filepath"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/gateway"
)

// place supplies config paths and the gateway address to agent adapters.
type place struct {
	home string
}

func here(home string) place { return place{home: home} }

// join is filepath.Join(home, elem...).
func (p place) join(elem ...string) string {
	return filepath.Join(append([]string{p.home}, elem...)...)
}

func (p place) gw() string { return gateway.URL() }
func (p place) v1() string { return p.gw() + "/v1" }

// ListsFor identifies the catalog an agent reads. Older profiles can share one.
func (a *Agent) ListsFor() string {
	id, _, _ := strings.Cut(a.ID, "@wsl:")
	// a named omp profile (omp#work) shares omp's lists: it is another
	// omp, not another agent with a catalog of its own
	id, _, _ = strings.Cut(id, "#")
	return id
}
