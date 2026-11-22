package library

import (
	"encoding/json"
	"strings"
	"testing"
)

// A backup carries hook definitions and their saved selections.
func TestCarryHooks(t *testing.T) {
	sandbox(t, "claude", "codex")
	ok(t)(SaveHook("", Hook{Name: "bark", Description: "Ping my phone", Event: "turn-end", Command: "curl -s https://api.day.app/KEY/done",
		Timeout: 10, Agents: []string{"codex", "claude"}}))
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	carried := mustJSON(t, b)
	var raw struct {
		Hooks []map[string]any `json:"hooks"`
	}
	json.Unmarshal([]byte(carried), &raw)
	if len(raw.Hooks) != 1 {
		t.Fatalf("hooks carried: %s", carried)
	}
	if got := raw.Hooks[0]; got["name"] != "bark" || got["event"] != "turn-end" || got["description"] != "Ping my phone" ||
		got["command"] != "curl -s https://api.day.app/KEY/done" || got["timeout"] != float64(10) || mustJSON(t, got["agents"]) != `["claude","codex"]` {
		t.Errorf("the hook carried: %v", got)
	}
	if strings.Contains(carried, "applied") || strings.Contains(carried, `"entry"`) {
		t.Errorf("what magpie wrote here is carried:\n%s", carried)
	}

	sandbox(t)
	putJSON(t, carried)
	if back, err := Collect(); err != nil || mustJSON(t, back) != carried {
		t.Fatalf("hook backup round trip: %+v, %v", back, err)
	}

	// the first computer takes it out
	none := []*Hook{}
	b.Hooks = &none
	putJSON(t, mustJSON(t, b))
	if l := mustLoad(t); len(l.Hooks) != 0 {
		t.Errorf("hooks left: %+v", l.Hooks)
	}
}

// A bundle from a magpie before hooks were carried has none, and knew
// nothing of this computer's: they stay.
func TestCarryOldBundleKeepsHooks(t *testing.T) {
	sandbox(t, "claude")
	ok(t)(SaveServer("", Server{Name: "github", Transport: "stdio", Command: "npx", Agents: []string{"claude"}}))
	b, err := Collect()
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	b.Hooks = nil
	old := mustJSON(t, b)
	if strings.Contains(old, `"hooks"`) {
		t.Fatalf("not as an older magpie wrote it: %s", old)
	}
	sandbox(t, "claude")
	ok(t)(SaveHook("", Hook{Name: "mine", Event: "turn-end", Command: "say mine", Agents: []string{"claude"}}))
	putJSON(t, old)
	l, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if l.Hooks == nil || len(*l.Hooks) != 1 || (*l.Hooks)[0].Name != "mine" {
		t.Fatalf("an older bundle changed the hooks: %s", mustJSON(t, l.Hooks))
	}

}

// A hook on an event a newer magpie knows and this one doesn't is carried
// as it comes: the agent it is given to has a problem, and the rest of the
// library comes in. A hook with no name or command, or one named twice,
// refuses the bundle.
func TestCarryNewerHooks(t *testing.T) {
	sandbox(t, "claude")
	ok(t)(SaveServer("", Server{Name: "github", Transport: "stdio", Command: "npx", Agents: []string{"claude"}}))
	b, err := Collect()
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	hooks := []*Hook{
		{Name: "later", Event: "turn-later", Command: "say later", Agents: []string{"claude", "newagent"}},
		{Name: "done", Event: "turn-end", Command: "say done", Agents: []string{"claude"}},
	}
	b.Hooks = &hooks
	sandbox(t, "claude")
	putJSON(t, mustJSON(t, b))
	if got := mustLoad(t).hook("later"); got == nil || got.Event != "turn-later" {
		t.Errorf("the carried event was lost: %+v", got)
	}

	for _, bad := range [][]*Hook{
		{{Name: "a b", Event: "turn-end", Command: "x"}},
		{{Name: "x", Event: "turn-end", Command: " "}},
		{{Name: "x", Event: "turn-end", Command: "x"}, {Name: "x", Event: "prompt", Command: "y"}},
		{nil},
	} {
		b.Hooks = &bad
		var in Bundle
		json.Unmarshal([]byte(mustJSON(t, b)), &in)
		if _, err := Put(&in); err == nil {
			t.Errorf("put %s", mustJSON(t, bad))
		}
	}
}
