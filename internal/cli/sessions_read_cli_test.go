package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/settings"
)

// magpie sessions read (RustCats on X): a fresh install reads no agent's
// sessions, so the list is empty and the agents found are off until
// `read on` allows them; `read off all` turns every one off again. A flag
// or an unknown agent is refused, never saved.
func TestSessionsRead(t *testing.T) {
	now := sessionsHome(t)
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{}
	}); err != nil {
		t.Fatal(err)
	}
	read := func(args ...string) (string, error) {
		var b bytes.Buffer
		err := sessionReadsTo(&b, args)
		return b.String(), err
	}
	out, err := read()
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "Not asked yet", "off  Pi (pi)")
	if l := runSessions(t, now); strings.Contains(l, "Parser refactor") || strings.Contains(l, "Add a README") {
		t.Fatalf("not asked, the list read sessions:\n%s", l)
	}

	out, err = read("on", "pi")
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "Agents found later: not read", "on   Pi (pi)")
	l := runSessions(t, now)
	if !strings.Contains(l, "Parser refactor") || !strings.Contains(l, "Add a README") {
		t.Fatalf("pi allowed, the list:\n%s", l)
	}

	if _, err := read("off", "all"); err != nil {
		t.Fatal(err)
	}
	if l := runSessions(t, now); strings.Contains(l, "Parser refactor") {
		t.Fatalf("off all, the list still read pi:\n%s", l)
	}

	before := settings.Load().SessionReads
	for _, bad := range [][]string{{"--help"}, {"on"}, {"on", "--help"}, {"on", "no-such-agent"}, {"maybe", "pi"}} {
		if _, err := read(bad...); err == nil || !strings.Contains(err.Error(), "usage: magpie sessions read") {
			t.Errorf("read %v: %v, want the usage", bad, err)
		}
	}
	if after := settings.Load().SessionReads; after.All != before.All || len(after.Agents) != len(before.Agents) {
		t.Errorf("a refused command changed the choice: %+v to %+v", before, after)
	}
}
