package library

import (
	"strings"
	"testing"
)

func TestRuleCheck(t *testing.T) {
	sandbox(t)
	for _, r := range []Rule{
		{Name: "", Body: "x"},
		{Name: "Style", Body: "x"},
		{Name: "a/b", Body: "x"},
		{Name: "style", Body: " \n"},
		{Name: "style", Body: "x", Agents: []string{"cursor"}},
		{Name: "style", Body: "x", Agents: []string{"codex"}},
		{Name: "style", Body: "x", Paths: []string{strings.Repeat("a", maxRulePath+1)}},
		{Name: "style", Body: strings.Repeat("a", maxRuleBody+1)},
	} {
		if _, err := SaveRule("", r); err == nil {
			t.Errorf("%+v was taken", r.Name)
		}
	}
	ok(t)(SaveRule("", Rule{Name: "r", Body: "x"}))
	if _, err := SaveRule("", Rule{Name: "r", Body: "y"}); err == nil {
		t.Error("a second rule called r")
	}
}

// Carried to another computer, the rules come along; a bundle from a
// magpie before them keeps this computer's.
func TestRulesCarried(t *testing.T) {
	sandbox(t)
	ok(t)(SaveRule("", Rule{Name: "style", Paths: []string{"*.go"}, Body: "gofmt."}))
	b, err := Collect()
	if err != nil {
		t.Fatal(err)
	}
	if b.Rules == nil || len(*b.Rules) != 1 || (*b.Rules)[0].Name != "style" {
		t.Fatalf("collected: %+v", b.Rules)
	}
	old := *b
	old.Rules = nil
	ok(t)(RemoveRules([]string{"style"}))
	ok(t)(SaveRule("", Rule{Name: "here", Body: "x"}))
	if _, err := Put(&old); err != nil {
		t.Fatal(err)
	}
	l, _ := load()
	if len(l.Rules) != 1 || l.Rules[0].Name != "here" {
		t.Errorf("an older bundle took this computer's rules: %+v", l.Rules)
	}
	if _, err := Put(b); err != nil {
		t.Fatal(err)
	}
	l, _ = load()
	if len(l.Rules) != 1 || l.Rules[0].Name != "style" {
		t.Errorf("after put: %+v", l.Rules)
	}
}
