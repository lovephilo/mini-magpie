package agent

import (
	"path/filepath"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/testenv"
)

// Of the providers serving the model the agent is on, Connect takes the
// account it is signed in to, then a subscription, over a relay listed
// first; on no model of its own, a subscription's before the first.
func TestConnectPrefersTheSubscription(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	for _, c := range []struct {
		cur  string
		opts []Option
		want string
	}{
		{"claude-opus-5-5", []Option{
			{Value: "group/auto", Ref: "group/auto", Group: RoutingGroups},
			{Value: "relay/claude-opus-5-5[1m]", Ref: "relay/claude-opus-5-5[1m]", Group: "Relay"},
			{Value: "other/claude-opus-5-5", Ref: "other/claude-opus-5-5", Group: "Other", sub: true},
			{Value: "claude/claude-opus-5-5", Ref: "claude/claude-opus-5-5", Group: "Claude", sub: true, own: true},
		}, "claude/claude-opus-5-5"},
		{"opus", []Option{
			{Value: "relay/claude-opus-5-5[1m]", Ref: "relay/claude-opus-5-5", Group: "Relay"},
			{Value: "claude/claude-opus-5-5[1m]", Ref: "claude/claude-opus-5-5", Group: "X"},
		}, "claude/claude-opus-5-5[1m]"},
		{"claude-opus-5-5", []Option{
			{Value: "relay/claude-opus-5-5", Ref: "relay/claude-opus-5-5", Group: "Relay"},
			{Value: "other/claude-opus-5-5", Ref: "other/claude-opus-5-5", Group: "Other", sub: true},
		}, "other/claude-opus-5-5"},
		{"", []Option{
			{Value: "stepfun/step-1", Ref: "stepfun/step-1", Group: "StepFun"},
			{Value: "claude/claude-sonnet-5-5", Ref: "claude/claude-sonnet-5-5", Group: "Claude", sub: true},
		}, "claude/claude-sonnet-5-5"},
		{"", []Option{
			{Value: "stepfun/step-1", Ref: "stepfun/step-1", Group: "StepFun"},
		}, "stepfun/step-1"},
	} {
		v := c.cur
		a := &Agent{ID: "x", Name: "X", Fields: []Field{{Key: "model",
			Get:     func() string { return v },
			Set:     func(s string) error { v = s; return nil },
			Options: func(map[string]string) []Option { return c.opts },
		}}}
		if err := a.Connect(); err != nil {
			t.Fatal(err)
		}
		if v != c.want {
			t.Errorf("on %q: connected on %q, want %q", c.cur, v, c.want)
		}
	}
}

// Picking a model on a disconnected Pi connects it and remembers its
// previous provider and model for Disconnect.
func TestPickConnectsFirst(t *testing.T) {
	home := syncHome(t)
	if err := provider.Save(provider.Provider{ID: "oa", Name: "OA", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"gpt-5.5", "gpt-5.4"}}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	writeFile(t, a.Path, `{"defaultProvider":"anthropic","defaultModel":"claude-opus-5-5"}`)
	var key, pick string
	for _, f := range a.Fields {
		for _, o := range f.Options(a.Values()) {
			if o.Ref == "oa/gpt-5.4" {
				key, pick = f.Key, o.Value
			}
		}
	}
	if pick == "" {
		t.Fatal("no oa/gpt-5.4 to pick")
	}
	if err := a.Pick(key, pick); err != nil {
		t.Fatal(err)
	}
	if !a.Wired() || a.Values()[key] != pick {
		t.Fatalf("picked %q: %v\n%s", pick, a.Values(), readFile(a.Path))
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"defaultProvider": "anthropic", "defaultModel": "claude-opus-5-5"} {
		if v, _ := edit.GetJSON(a.Path, k); v != want {
			t.Fatalf("%s = %q after disconnecting:\n%s", k, v, readFile(a.Path))
		}
	}
}

// The switch says how it chose the model it connected Pi on.
func TestConnectSaysHow(t *testing.T) {
	home := syncHome(t)
	if err := provider.Save(provider.Provider{ID: "aaa", Name: "AAA", Chat: "https://a.example/v1", Key: "k", Models: []string{"first", "claude-opus-5-5", "claude-sonnet-5-5"}}); err != nil {
		t.Fatal(err)
	}
	a := pi(home)
	writeFile(t, a.Path, `{"defaultProvider":"anthropic","defaultModel":"claude-opus-5-5"}`)
	how, err := a.ConnectHow()
	if err != nil {
		t.Fatal(err)
	}
	if how != (Connection{How: "same", Field: "model", Value: "magpie/aaa/claude-opus-5-5"}) {
		t.Fatalf("connected %+v:\n%s", how, readFile(a.Path))
	}
	if how, _ := a.ConnectHow(); how.How != "kept" {
		t.Fatalf("again while connected: %+v", how)
	}
	if err := a.Apply("model", "magpie/aaa/claude-sonnet-5-5"); err != nil {
		t.Fatal(err)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if how, err := a.ConnectHow(); err != nil || how.How != "again" {
		t.Fatalf("switched on again: %+v %v", how, err)
	}
	if m := a.Values()["model"]; m != "magpie/aaa/claude-sonnet-5-5" {
		t.Fatalf("back on %q", m)
	}
	if err := a.Disconnect(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, a.Path, `{"defaultProvider":"anthropic","defaultModel":"claude-haiku-9"}`)
	if how, err := a.ConnectHow(); err != nil || how.How != "first" || how.Value == "" {
		t.Fatalf("on a model magpie lacks: %+v %v", how, err)
	}
}
