package agent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// reseatHome is a sandbox HOME with two providers, one of them "cop" in the
// place of Copilot, alongside Pi and a local Aider plugin.
func reseatHome(t *testing.T) {
	t.Helper()
	pluggedHome(t, strings.Replace(aiderSrc, "~/.aider.conf.yml", "~/.aider/config.yml", 1))
	for _, p := range []provider.Provider{
		{ID: "cop", Name: "Cop", Chat: "https://cop.example/v1", Key: "k", Models: []string{"gpt-5", "claude-sonnet-4.5", "only-here"}},
		{ID: "ds", Name: "DS", Chat: "https://ds.example/v1", Key: "k", Models: []string{"gpt-5", "claude-sonnet-4-5-20250929"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
}

// A group Claude Code is on carries its [1m] mark in the agent's own
// settings, as a model's does. sameModel reads that ref back when the
// group's model is down to one provider and the agent has to be moved to
// the same model elsewhere, so the mark has to come off there too: leaving
// it on compares "auto-gpt-5[1m]" with "auto-gpt-5" and finds nothing,
// and an agent whose group is gone is left on it.
func TestSameModelTakesTheOneMMarkOffAGroupRef(t *testing.T) {
	reseatHome(t)
	for _, p := range []provider.Provider{
		{ID: "other", Name: "Other", Chat: "https://other.example/v1", Key: "k", Models: []string{"gpt-5"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	opts := []Option{{Value: "magpie/group/auto-gpt-5", Ref: "group/auto-gpt-5"}, {Value: "other/gpt-5", Ref: "other/gpt-5"}}
	if got := sameModel(opts, "group/auto-gpt-5[1m]", ""); got.Ref != "other/gpt-5" {
		t.Errorf("[1m] on the group: %+v", got)
	}
	if got := sameModel(opts, "group/auto-gpt-5", ""); got.Ref != "other/gpt-5" {
		t.Errorf("the bare group: %+v", got)
	}
	// a group that is nobody else's still gives nothing (nothing to move to)
	none := []Option{{Value: "magpie/group/mine", Ref: "group/mine"}, {Value: "other/gpt-5", Ref: "other/gpt-5"}}
	if got := sameModel(none, "group/mine[1m]", ""); got.Ref != "" {
		t.Errorf("a group of the user's own: %+v", got)
	}
}

func mustFind(t *testing.T, id string) *Agent {
	t.Helper()
	a, err := Find(id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func mustApply(t *testing.T, a *Agent, key, v string) {
	t.Helper()
	mustApplyAs(t, a, key, v, v)
}

// mustApplyAs applies v and expects want written: a found group picked by
// its old id is written as auto/<model>
func mustApplyAs(t *testing.T, a *Agent, key, v, want string) {
	t.Helper()
	if err := a.Apply(key, v); err != nil {
		t.Fatalf("%s %s=%s: %v", a.ID, key, v, err)
	}
	if got := a.Field(key).Get(); got != want {
		t.Fatalf("%s %s: %q, want %q", a.ID, key, got, want)
	}
}

// #200: a provider switched off takes its models away from the agents on
// them — to the same model from a provider still on, the same model spelt
// another way, else the agent's own default — not left for the next
// request to be refused.
func TestReseatOff(t *testing.T) {
	for _, tc := range []struct{ from, to string }{
		{"cop/gpt-5", "ds/gpt-5"},
		{"cop/claude-sonnet-4.5", "ds/claude-sonnet-4-5-20250929"},
	} {
		t.Run(tc.from, func(t *testing.T) {
			reseatHome(t)
			pi, aider := mustFind(t, "pi"), mustFind(t, "aider")
			mustApply(t, pi, "model", "magpie/"+tc.from)
			mustApply(t, aider, "model", "magpie/cop/only-here")
			moves, err := Reseat(func() error { return provider.SetOff("cop", true) })
			if err != nil {
				t.Fatal(err)
			}
			if got := pi.Field("model").Get(); got != "magpie/"+tc.to {
				t.Errorf("Pi model = %q, want magpie/%s", got, tc.to)
			}
			if got := aider.Field("model").Get(); got != "" {
				t.Errorf("Aider model = %q, want its default", got)
			}
			want := []Move{
				{Agent: "Aider", Field: "model", From: "cop/only-here"},
				{Agent: "Pi", Field: "model", From: tc.from, To: tc.to},
			}
			if len(moves) != len(want) || !slices.Contains(moves, want[0]) || !slices.Contains(moves, want[1]) {
				t.Errorf("moves: %+v, want %+v", moves, want)
			}
			if moves, err := Reseat(func() error { return provider.SetOff("cop", false) }); err != nil || len(moves) != 0 {
				t.Fatalf("provider on again: %+v %v", moves, err)
			}
		})
	}
}

// A provider removed moves its agents as one switched off does; one no
// agent is on moves nothing.
func TestReseatDelete(t *testing.T) {
	reseatHome(t)
	c := mustFind(t, "pi")
	mustApply(t, c, "model", "magpie/cop/only-here")
	moves, err := Reseat(func() error { return provider.Delete("ds") })
	if err != nil || len(moves) != 0 {
		t.Fatalf("an unused provider: %+v %v", moves, err)
	}
	if moves, err = Reseat(func() error { return provider.Delete("cop") }); err != nil || len(moves) != 1 {
		t.Fatalf("delete: %+v %v", moves, err)
	}
	// nothing else serves it: Pi as installed
	if got := c.Field("model").Get(); got != "" {
		t.Fatalf("Pi: %q", got)
	}
}

func TestModelKey(t *testing.T) {
	for a, b := range map[string]string{
		"claude-sonnet-4.5":         "claude-sonnet-4-5-20250929",
		"anthropic/claude-opus-4.6": "claude-opus-4-6",
		"gpt-5.1-codex":             "GPT-5.1-codex",
		"gemini-2.5-pro-2025-06-17": "gemini-2.5-pro",
	} {
		if modelKey(a) != modelKey(b) {
			t.Errorf("%s ≠ %s", a, b)
		}
	}
	if modelKey("gpt-5") == modelKey("gpt-5-mini") {
		t.Error("gpt-5 = gpt-5-mini")
	}
}

// An agent that can't be moved (its config unwritable) doesn't fail the
// change, which is made already: the others are moved and it is a move with
// its error. An error here kept a removed provider's editor open in the
// panel, the provider still listed, and a second Remove said "no provider".
func TestReseatUnmovable(t *testing.T) {
	reseatHome(t)
	pi, aider := mustFind(t, "pi"), mustFind(t, "aider")
	mustApply(t, pi, "model", "magpie/cop/only-here")
	mustApply(t, aider, "model", "magpie/cop/only-here")
	dir := filepath.Dir(aider.Path)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if f, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		f.Close()
		t.Skip("a read-only folder is writable here (root?)")
	}
	if err := os.Chmod(aider.Path, 0o444); err != nil {
		t.Fatal(err)
	}

	moves, err := Reseat(func() error { return provider.Delete("cop") })
	if err != nil {
		t.Fatalf("the provider is removed, but Reseat said: %v", err)
	}
	if _, err := provider.Find("cop"); err == nil {
		t.Fatal("cop still there")
	}
	if got := pi.Field("model").Get(); got != "" {
		t.Errorf("Pi did not move: %q", got)
	}
	var stuck *Move
	for i, m := range moves {
		if m.Agent == "Aider" {
			stuck = &moves[i]
		}
	}
	if len(moves) != 2 || stuck == nil || stuck.Error == "" || stuck.To != "" || stuck.From != "cop/only-here" {
		t.Fatalf("moves: %+v", moves)
	}
	if s := stuck.String(); !strings.Contains(s, "not moved") {
		t.Errorf("String: %q", s)
	}
}

// Found groups turned off (蓝猫 on Discord) take every group/auto-… away:
// an agent on one is moved to its model from the first provider still
// serving it, however that one spells it, rather than to its own default.
func TestReseatFoundGroupsOff(t *testing.T) {
	reseatHome(t)
	pi, aider := mustFind(t, "pi"), mustFind(t, "aider")
	mustApplyAs(t, pi, "model", "magpie/group/auto-gpt-5", "magpie/auto/gpt-5")
	const group = "group/auto-claude-sonnet-4-5"
	mustApplyAs(t, aider, "model", "magpie/"+group, "magpie/"+provider.PublicRef(group))
	moves, err := Reseat(func() error { return provider.SetAutoGroups(false) })
	if err != nil {
		t.Fatal(err)
	}
	if got := pi.Field("model").Get(); got != "magpie/cop/gpt-5" {
		t.Errorf("Pi model = %q", got)
	}
	if got := aider.Field("model").Get(); got != "magpie/cop/claude-sonnet-4.5" {
		t.Errorf("Aider model = %q", got)
	}
	if len(moves) != 2 || !slices.Contains(moves, Move{Agent: "Pi", Field: "model", From: "auto/gpt-5", To: "cop/gpt-5"}) {
		t.Errorf("moves: %+v", moves)
	}
	if moves, err = Reseat(func() error { return provider.SetAutoGroups(true) }); err != nil || len(moves) != 0 {
		t.Fatalf("groups on again: %+v %v", moves, err)
	}
}

// #2671 (timonwong): a provider switched off for a while leaves the found
// group of a model another provider still serves, so an agent on that
// group stays on it, rather than being rewritten to the one provider left
// and not put back when the provider is on again. A model only the
// switched-off provider served still moves.
func TestReseatKeepsAFoundGroupWithAProviderOff(t *testing.T) {
	reseatHome(t)
	pi, aider := mustFind(t, "pi"), mustFind(t, "aider")
	mustApplyAs(t, pi, "model", "magpie/group/auto-gpt-5", "magpie/auto/gpt-5")
	mustApply(t, aider, "model", "magpie/cop/only-here")
	moves, err := Reseat(func() error { return provider.SetOff("cop", true) })
	if err != nil {
		t.Fatal(err)
	}
	if got := pi.Field("model").Get(); got != "magpie/auto/gpt-5" {
		t.Errorf("Pi model with cop off: %q", got)
	}
	if got := aider.Field("model").Get(); got != "" {
		t.Errorf("Aider with cop off: %q", got)
	}
	if len(moves) != 1 || moves[0] != (Move{Agent: "Aider", Field: "model", From: "cop/only-here"}) {
		t.Errorf("moves with cop off: %+v", moves)
	}
	if _, _, ok := provider.Resolve("group/auto-gpt-5"); !ok {
		t.Error("group/auto-gpt-5 gone with cop off")
	}
	// on again, nobody is moved, and the group has cop in it again
	if moves, err = Reseat(func() error { return provider.SetOff("cop", false) }); err != nil || len(moves) != 0 {
		t.Fatalf("on again: %+v %v", moves, err)
	}
	if got := pi.Field("model").Get(); got != "magpie/auto/gpt-5" {
		t.Errorf("Pi model on again: %q", got)
	}
}
