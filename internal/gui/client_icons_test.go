package gui

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/memdistill"
)

// genericIcon are the clients magpie has no logo for yet, drawn with the
// generic cube on purpose (#4487). Each leaves this list when its real
// logo, from the app or its vendor, is added.
var genericIcon = map[string]bool{"raft": true}

// Every registered client has a name and a usable icon for Routing, Usage,
// and Sessions. An unknown client keeps its own name and the generic icon;
// a plugin may supply its own picture or use that icon until it has one.
func TestEveryClientHasNameAndIcon(t *testing.T) {
	sandboxHome(t)
	installFixtureAgent(t)
	js, err := os.ReadFile("assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const pngIcons = new Set\(\[([^\]]*)\]\)`).FindSubmatch(js)
	if m == nil {
		t.Fatal("app.js's pngIcons isn't found")
	}
	png := map[string]bool{}
	for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(m[1], -1) {
		png[string(q[1])] = true
	}
	exists := func(f string) bool { _, err := os.Stat("assets/icons/" + f); return err == nil }

	clients := map[string]bool{}
	for _, a := range agent.Clients() {
		clients[a.ID] = true
		if strings.TrimSpace(a.Name) == "" {
			t.Errorf("%s has no name", a.ID)
		}
		switch {
		case a.Icon == "generic":
			if !genericIcon[a.ID] && a.Plugin == "" {
				t.Errorf("%s is drawn with the generic cube: give it its real logo", a.ID)
			}
		case a.Plugin != "" && strings.HasPrefix(a.Icon, "file:"):
			// Plugin pictures are served by /api/icons, not bundled assets.
		case a.Icon == "" || strings.HasPrefix(a.Icon, "file:") || strings.ContainsAny(a.Icon, ":/"):
			t.Errorf("%s's icon %q isn't one of magpie's", a.ID, a.Icon)
		case png[a.Icon]:
			if !exists(a.Icon + ".png") {
				t.Errorf("%s's icon: pngIcons names %s, with no icons/%[2]s.png", a.ID, a.Icon)
			}
		case exists(a.Icon+".svg") && !strings.HasSuffix(a.Icon, "-color"):
			// an SVG without -color is drawn as a mask: one tone, its
			// shape. A logo that is a filled tile (OpenMausBot's black
			// square with a silver cursor) turns into a plain black square.
			b, _ := os.ReadFile("assets/icons/" + a.Icon + ".svg")
			if strings.Contains(string(b), "Gradient") {
				t.Errorf("%s's icon %s has its own colours but isn't named -color, so it is drawn as one-tone mask", a.ID, a.Icon)
			}
		case !exists(a.Icon + ".svg"):
			if exists(a.Icon + ".png") {
				t.Errorf("%s's icon %s is a PNG app.js's pngIcons doesn't name, so it is drawn as the cube", a.ID, a.Icon)
			} else {
				t.Errorf("%s's icon %s has no file in icons/", a.ID, a.Icon)
			}
		}
	}
	for id := range genericIcon {
		if !clients[id] {
			t.Errorf("genericIcon names %s, which is no client", id)
		}
	}
	for _, id := range []string{"pi", "test-agent", "magpie", "kimi-code-desktop", memdistill.Agent} {
		if !clients[id] {
			t.Errorf("registered client %s is missing", id)
		}
	}
}
