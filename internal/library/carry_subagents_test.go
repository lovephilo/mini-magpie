package library

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// carriedSubagent is a library with a server, a skill and a subagent that
// names both, with historical agent selections in the backup.
func carriedSubagent(t *testing.T) (string, string) {
	t.Helper()
	h := sandbox(t, "claude", "codex")
	ok(t)(SaveServer("", Server{Name: "github", Transport: "stdio", Command: "npx", Agents: []string{"claude"}}))
	skill(t, filepath.Join(h, "src/tdd"), "tdd", "Tests first")
	ok(t)(InstallSkills(filepath.Join(h, "src"), []string{"tdd"}, []string{"claude"}))
	s := reviewer
	ok(t)(SaveSubagent("", s))
	ok(t)(change(func(l *Library) error {
		l.subagent(s.Name).Agents = []string{"claude", "codex"}
		return nil
	}))
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	return h, mustJSON(t, b)
}

func putJSON(t *testing.T, j string) *Result {
	t.Helper()
	var in Bundle
	if err := json.Unmarshal([]byte(j), &in); err != nil {
		t.Fatal(err)
	}
	r, err := Put(&in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A backup carries a subagent definition without local ownership records.
func TestCarrySubagents(t *testing.T) {
	_, carried := carriedSubagent(t)
	var raw struct {
		Subagents []map[string]any `json:"subagents"`
	}
	json.Unmarshal([]byte(carried), &raw)
	if len(raw.Subagents) != 1 {
		t.Fatalf("subagents carried: %s", carried)
	}
	got := raw.Subagents[0]
	if got["name"] != "reviewer" || got["prompt"] == "" || got["description"] == "" ||
		mustJSON(t, got["skills"]) != `["gone","tdd"]` || mustJSON(t, got["mcp"]) != `["github","gone"]` || mustJSON(t, got["agents"]) != `["claude","codex"]` {
		t.Errorf("the subagent carried: %v", got)
	}
	// this computer's own: which files magpie wrote, and their hashes
	if strings.Contains(carried, "applied") || strings.Contains(carried, "reviewer.md") || strings.Contains(carried, "reviewer.toml") || strings.Contains(carried, `"hash"`) {
		t.Errorf("what magpie wrote here is carried:\n%s", carried)
	}

	sandbox(t, "claude", "codex")
	putJSON(t, carried)
	// carried back as it came; put again, nothing is written
	back, _ := Collect()
	if mustJSON(t, back) != carried {
		t.Errorf("carried back differs:\n%s\n%s", mustJSON(t, back), carried)
	}
	if r := putJSON(t, carried); len(r.Changed) != 0 {
		t.Errorf("putting the same again wrote %v", r.Changed)
	}

	// taken out on the first computer: the bundle says none, and the
	// second computer's files go
	var m map[string]json.RawMessage
	json.Unmarshal([]byte(carried), &m)
	m["subagents"] = json.RawMessage("[]")
	none := mustJSON(t, m)
	var in Bundle
	json.Unmarshal([]byte(none), &in)
	if in.Subagents == nil || len(*in.Subagents) != 0 {
		t.Fatalf("an empty list read as none known: %s", none)
	}
	putJSON(t, none)
	if l, _ := load(); len(l.Subagents) != 0 {
		t.Errorf("subagents left: %+v", l.Subagents)
	}
}

// A bundle from a magpie that didn't carry subagents knows nothing of
// them: the ones here and their files stay.
func TestCarryOldBundleKeepsSubagents(t *testing.T) {
	_, carried := carriedSubagent(t)
	var m map[string]json.RawMessage
	json.Unmarshal([]byte(carried), &m)
	delete(m, "subagents")
	old := mustJSON(t, m)
	putJSON(t, old)
	l, _ := load()
	if len(l.Subagents) != 1 || l.Subagents[0].Name != "reviewer" {
		t.Errorf("an old bundle took the subagents: %+v", l.Subagents)
	}
}

// A newer magpie's bundle: a field this one doesn't know, and an agent it
// can't give subagents to, which stays ticked to be carried on as it came.
// A name that isn't one is refused: it is a file's name in every agent.
func TestCarryNewerSubagents(t *testing.T) {
	_, carried := carriedSubagent(t)
	newer := strings.Replace(carried, `"agents":["claude","codex"]`, `"agents":["claude","codex","kimi"],"model":"fast"`, 1)
	if newer == carried {
		t.Fatal("no agents to change")
	}
	sandbox(t, "claude", "codex")
	putJSON(t, newer)
	if l, _ := load(); len(l.Subagents) != 1 || !strings.Contains(strings.Join(l.Subagents[0].Agents, ","), "kimi") {
		t.Errorf("the newer magpie's tick went: %+v", l.Subagents)
	}
	var in Bundle
	json.Unmarshal([]byte(strings.Replace(carried, `"name":"reviewer"`, `"name":"../../evil"`, 1)), &in)
	if _, err := Put(&in); err == nil {
		t.Error("a subagent named ../../evil was put")
	}
}
