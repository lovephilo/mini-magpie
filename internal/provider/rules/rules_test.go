package rules

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCleanAndMatchRule(t *testing.T) {
	members := []string{"a/fast", "b/big", "c/alt"}
	cleaned, err := Clean([]Rule{
		{Use: " b/big ", More: []string{"c/alt", "b/big"}, Tokens: 100000, UseEffort: " HIGH "},
		{Use: "a/fast", Where: []Cond{{Field: "effort", Op: "not", Value: "off"}}},
	}, members)
	if err != nil {
		t.Fatal(err)
	}
	if cleaned[0].Use != "b/big" || !slices.Equal(cleaned[0].More, []string{"c/alt"}) || cleaned[0].UseEffort != "high" {
		t.Fatalf("cleaned[0] = %+v", cleaned[0])
	}
	if idx := MatchRule(cleaned, RuleRequest{Tokens: 120000}); idx != 0 {
		t.Fatalf("MatchRule long request = %d, want 0", idx)
	}
	if idx := MatchRule(cleaned, RuleRequest{Tokens: 1000, Thinking: true}); idx != 1 {
		t.Fatalf("MatchRule thinking request = %d, want 1", idx)
	}
	if then := ThenUses(cleaned, RuleRequest{Tokens: 120000, Thinking: true}, 1, cleaned[0].Uses()); !slices.Equal(then, []string{"a/fast"}) {
		t.Fatalf("ThenUses = %q, want [a/fast]", then)
	}
}

func TestParseRuleRoundTripAndResolveMember(t *testing.T) {
	target := Target{
		ID:         "auto",
		Members:    []string{"a/m1:high", "b/m2"},
		Classifier: "a/m1:high",
		PlainModel: func(m string) string {
			base, _, _ := strings.Cut(m, ":")
			return base
		},
	}
	line := `use=m1,m2 use-effort=medium tokens=200k time=09:00-18:00 days=mon-fri tz=Asia/Shanghai folders="~/My Work,/srv/oss" when="effort is not off"`
	r, at, cls, err := ParseRule(target, RuleWords(line))
	if err != nil {
		t.Fatal(err)
	}
	if at != 0 || cls != "" || r.Use != "a/m1:high" || !slices.Equal(r.More, []string{"b/m2"}) || r.Tokens != 200000 || r.UseEffort != "medium" {
		t.Fatalf("parsed = %+v (at=%d cls=%q)", r, at, cls)
	}
	formatted := r.Line()
	back, _, _, err := ParseRule(target, RuleWords(formatted))
	if err != nil {
		t.Fatalf("round-trip %q failed: %v", formatted, err)
	}
	if back.Line() != formatted {
		t.Fatalf("round-trip mismatch:\n got: %s\nwant: %s", back.Line(), formatted)
	}
}

func TestTimeWindowCondAndFolderUnder(t *testing.T) {
	w, err := ParseTimeWindow("22:00-08:00@UTC")
	if err != nil {
		t.Fatal(err)
	}
	w.Days = []string{"fri"}
	// Saturday 02:00 UTC belongs to Friday's overnight 22:00-08:00 window.
	satEarly := time.Date(2026, 10, 17, 2, 0, 0, 0, time.UTC)
	if !w.Holds(satEarly) {
		t.Fatalf("Friday overnight window should hold at %v", satEarly)
	}

	c, err := ParseCond("message contains run the tests")
	if err != nil {
		t.Fatal(err)
	}
	if !c.Holds(RuleRequest{Message: "please RUN THE TESTS now"}) || c.Holds(RuleRequest{Message: "hello"}) {
		t.Fatalf("Cond.Holds unexpected for %+v", c)
	}

	restore := SetFolderEnv(false, func() string { return "/home/me" })
	defer restore()
	if !FolderUnder("/home/me/proj/sub", "~/proj") || FolderUnder("/home/me/proj2", "~/proj") {
		t.Fatal("FolderUnder boundary mismatch")
	}
	if !FolderUnder("/mnt/c/Users/Me/Work", `C:\users\me\work`) {
		t.Fatal("WSL/Windows drive equivalence mismatch")
	}
}
