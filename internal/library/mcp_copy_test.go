package library

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/mcpauth/mcpauthtest"
)

// #1478 (xiaozhu1337): a project magpie doesn't keep gets the library's
// servers by pasting them. What is copied for an agent is, byte for byte,
// the file magpie writes into a fresh project of its own for that agent,
// and a server the agent can't reach that way is said, not left in.
func TestConfigOfServersIsTheProjectFile(t *testing.T) {
	toySandbox(t)
	if target := targetByID("toy"); target == nil || target.MCP == nil {
		t.Fatal("the plugin's user-wide MCP target wasn't detected")
	}
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "fs"}, Env: map[string]string{"ROOT": "${HOME}/src"}}))
	ok(t)(SaveServer("", Server{Name: "docs", Transport: "http", URL: "https://docs.example/mcp", Headers: map[string]string{"Authorization": "Bearer ${DOCS_TOKEN}"}}))
	ok(t)(SaveServer("", Server{Name: "feed", Transport: "sse", URL: "https://feed.example/sse"}))
	proj := filepath.Join(t.TempDir(), "app")
	write(t, filepath.Join(proj, "README"), "app\n")
	ok(t)(AddProject(proj))
	names := []string{"docs", "feed", "fs"}
	for _, n := range names {
		if _, err := ProjectServer(proj, n, []string{"pi"}); err != nil {
			t.Fatal(err)
		}
	}
	c, err := ConfigOfServers("pi", names)
	if err != nil {
		t.Fatal(err)
	}
	if c.File != ".pi/mcp.json" || !slices.Equal(c.Skipped, []string{"feed"}) {
		t.Fatalf("Pi project file %q, skipped %v", c.File, c.Skipped)
	}
	projectFile := filepath.Join(proj, filepath.FromSlash(c.File))
	if want := read(t, projectFile); c.Text != want {
		t.Errorf("copied\n%s\nbut the project has\n%s", c.Text, want)
	}
	servers := piServers(t, projectFile)
	docsHeaders, _ := servers["docs"]["headers"].(map[string]any)
	fsEnv, _ := servers["fs"]["env"].(map[string]any)
	if len(servers) != 2 || servers["docs"]["url"] != "https://docs.example/mcp" || docsHeaders["Authorization"] != "Bearer ${DOCS_TOKEN}" ||
		servers["fs"]["command"] != "npx" || fsEnv["ROOT"] != "${HOME}/src" {
		t.Errorf("Pi project servers: %+v", servers)
	}
	// one magpie is signed in to is reached through the gateway, as a
	// project of magpie's is given it (#615)
	fk := mcpauthtest.New(t)
	if _, err := SaveServer("", Server{Name: "neon", Transport: "http", URL: fk.URL}); err != nil {
		t.Fatal(err)
	}
	fk.SignIn(t, "neon")
	if c, err := ConfigOfServers("pi", []string{"neon"}); err != nil || !strings.Contains(c.Text, "/mcp/neon") || strings.Contains(c.Text, fk.URL) {
		t.Errorf("a signed-in server: %+v %v", c, err)
	}
	if _, err := ConfigOfServers("pi", []string{"nope"}); err == nil {
		t.Error("a server the library hasn't was copied")
	}
	if _, err := ConfigOfServers("toy", names); err == nil {
		t.Error("an agent with only a user-wide MCP file was given a project file")
	}
	if c, err := ConfigOfServers("pi", []string{"feed"}); err != nil || c.Text != "" || !slices.Equal(c.Skipped, []string{"feed"}) {
		t.Errorf("only an SSE server, for Pi: %+v %v", c, err)
	}
}

func serverNamed(t *testing.T, name string) *Server {
	t.Helper()
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	return l.server(name)
}
