package library

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
)

func TestToolsOffNotPretended(t *testing.T) {
	h := sandbox(t, "codex", "cursor")
	agents := []string{"codex", "cursor", "pi"}
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Agents: agents, DisabledTools: []string{"write_file"}}))
	cursor := read(t, filepath.Join(h, ".cursor", "mcp.json"))
	if !strings.Contains(cursor, `"npx"`) || strings.Contains(cursor, "write_file") {
		t.Errorf("cursor:\n%s", cursor)
	}
	codex := filepath.Join(h, ".codex", "config.toml")
	if file := read(t, codex); strings.Contains(file, "disabled_tools") {
		t.Errorf("the Library tool switch was written to a declared target:\n%s", file)
	}
	if err := edit.SetTOMLKey(codex, "mcp_servers.fs", "disabled_tools", []string{"user_disabled"}); err != nil {
		t.Fatal(err)
	}

	// An editor save keeps both the Library setting and the agent's own list.
	ok(t)(SaveServer("fs", Server{Name: "fs", Transport: "stdio", Command: "uvx", Agents: agents}))
	if file := read(t, codex); !strings.Contains(file, "user_disabled") || strings.Contains(file, "write_file") {
		t.Errorf("the agent's own tool settings changed:\n%s", file)
	}
	if s := loaded(t).server("fs"); !slices.Equal(s.DisabledTools, []string{"write_file"}) {
		t.Errorf("the save dropped the Library's tool settings: %v", s.DisabledTools)
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range agents {
		if a := agentView(t, v, id); a.MCP == "" {
			t.Errorf("%s lost its MCP target", id)
		}
	}
	if _, err := ServerTools("fs", []string{"a\nb"}); err == nil {
		t.Error("a name with a line break kept")
	}
	if _, err := ServerTools("nope", []string{"a"}); err == nil {
		t.Error("no error for a server the Library hasn't")
	}
}
