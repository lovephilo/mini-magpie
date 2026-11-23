package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func runSearch(t *testing.T, show bool, args ...string) (string, error) {
	t.Helper()
	var b bytes.Buffer
	var err error
	if show {
		err = sessionsShowTo(&b, args)
	} else {
		err = sessionsSearchTo(&b, args)
	}
	return b.String(), err
}

// magpie sessions search (yansheng1003 on X): the Sessions page's search
// over every agent's sessions, from the command line, each hit named so that
// show reads it.
func TestSessionsSearch(t *testing.T) {
	sessionsHome(t)
	out, err := runSearch(t, false, "a", "readme")
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, `1 session says "a readme":`, "1. "+fixPiOther, "/work/other · ", "user: Add [a README]", "magpie sessions show <agent:id> --find")

	if out, err = runSearch(t, false, "readme", "--agent", "Pi"); err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "1. "+fixPiOther, "user: Add a [README]")
	// the fixtures are from September 2026: none was used today
	if out, _ = runSearch(t, false, "readme", "--days", "today"); !strings.Contains(out, "No session says") {
		t.Errorf("--days today found an old session:\n%s", out)
	}
	if out, _ = runSearch(t, false, "readme", "--days", "all"); !strings.Contains(out, fixPiOther) {
		t.Errorf("--days all left it out:\n%s", out)
	}

	if out, err = runSearch(t, false, "--json", "readme"); err != nil {
		t.Fatal(err)
	}
	var found sessions.SaidFound
	if err := json.Unmarshal([]byte(out), &found); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(found.Hits) != 1 || found.Hits[0].Session.Agent != "pi" || found.Hits[0].Hit.Match == "" || found.Listing || found.Indexed != found.Total {
		t.Fatalf("json: %+v", found)
	}
	if strings.Contains(found.Hits[0].Session.Path, os.Getenv("HOME")) {
		t.Errorf("the path isn't under ~: %s", found.Hits[0].Session.Path)
	}

	// words that start with a dash, after --
	if _, err := runSearch(t, false, "--", "--readme"); err != nil {
		t.Errorf("after -- every argument is words: %v", err)
	}
}

// magpie sessions show reads one session as text, from where the words
// were said, or as the page's transcript in --json; an id alone is
// enough when one agent has it.
func TestSessionsShow(t *testing.T) {
	sessionsHome(t)
	out, err := runSearch(t, true, fixPiOther)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, fixPiOther, "/work/other · ", "user:\nAdd a README")
	if out, err = runSearch(t, true, "0199cccc-1111-7222-8333-444455556666", "--find", "README"); err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, fixPiOther, "Add a README")
	if out, err = runSearch(t, true, fixPiOther, "--json"); err != nil {
		t.Fatal(err)
	}
	var j struct {
		Session    sessions.Session    `json:"session"`
		Transcript sessions.Transcript `json:"transcript"`
	}
	if err := json.Unmarshal([]byte(out), &j); err != nil || j.Session.ID == "" || len(j.Transcript.Parts) == 0 {
		t.Fatalf("json %v: %s", err, out)
	}
	if _, err := runSearch(t, true, "pi:nope"); err == nil || !strings.Contains(err.Error(), "no session pi:nope") {
		t.Errorf("a session that isn't there: %v", err)
	}
	// reading on from where a read stopped
	if out, err = runSearch(t, true, fixPiOther, "--from", "1"); err != nil || !strings.Contains(out, "(messages before 1 left out)") || strings.Contains(out, "[0]") {
		t.Errorf("--from 1: %v\n%s", err, out)
	}
}

func TestSessionsSearchFlags(t *testing.T) {
	sessionsHome(t)
	for _, c := range []struct {
		show bool
		args []string
		want string
	}{
		{false, []string{"readme", "--bogus"}, `unknown flag "--bogus"`},
		{false, []string{"readme", "--find", "x"}, `unknown flag "--find"`},
		{false, []string{"readme", "--limit"}, "--limit takes a value"},
		{false, []string{"readme", "--limit", "0"}, "--limit takes a number from 1 to 100"},
		{false, []string{"readme", "--days", "soon"}, "--days takes a number"},
		{false, []string{"readme", "--json=1"}, "--json takes no value"},
		{false, []string{"--agent", "nobody", "readme"}, `unknown agent "nobody"`},
		{false, []string{}, sessionsSearchUsage},
		{false, []string{"?!"}, "nothing to search for"},
		{true, []string{fixPiOther, "--agent", "pi"}, `unknown flag "--agent"`},
		{true, []string{fixPiOther, "--from", "x"}, "--from takes a number"},
		{true, []string{fixPiOther, "other"}, "one session at a time"},
		{true, []string{"--help"}, sessionsShowUsage},
		{true, []string{}, sessionsShowUsage},
	} {
		_, err := runSearch(t, c.show, c.args...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.args, err, c.want)
		}
	}
	for args, want := range map[string]string{
		"sessions search --help":    sessionsSearchUsage,
		"sessions show -h":          sessionsShowUsage,
		"sessions search readme -h": sessionsSearchUsage,
		"sessions --help":           sessionsUsage,
	} {
		a := strings.Fields(args)
		if !helpAsked(a) || helpFor(a) != want {
			t.Errorf("%s: %q", args, helpFor(a))
		}
	}
}

// Until the user answers which agents' sessions magpie may read, search
// and show read nothing, not even to index, and say how to allow it.
func TestSessionsSearchNotAsked(t *testing.T) {
	sessionsHome(t)
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{}
	}); err != nil {
		t.Fatal(err)
	}
	for _, show := range []bool{false, true} {
		arg := "readme"
		if show {
			arg = fixPiOther
		}
		out, err := runSearch(t, show, arg)
		if !errors.Is(err, errNotAsked) || out != "" {
			t.Errorf("show %v: %v\n%s", show, err, out)
		}
	}
	if _, err := os.Stat(sessions.SaidPath()); !os.IsNotExist(err) {
		t.Errorf("the index was made before reads were allowed: %v", err)
	}
	// asked, with Pi turned off: Pi's sessions are neither found nor read
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, Agents: map[string]bool{"pi": false}}
	}); err != nil {
		t.Fatal(err)
	}
	if out, err := runSearch(t, false, "readme"); err != nil || strings.Contains(out, fixPiOther) {
		t.Errorf("Pi isn't read: %v\n%s", err, out)
	}
	if _, err := runSearch(t, true, fixPiOther); !errors.Is(err, sessions.ErrNotRead) {
		t.Errorf("show of an agent not read: %v", err)
	}
	if _, err := runSearch(t, false, "readme", "--agent", "pi"); !errors.Is(err, sessions.ErrNotRead) {
		t.Errorf("--agent of an agent not read: %v", err)
	}
}
