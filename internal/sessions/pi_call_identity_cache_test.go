package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A v16 shard cannot tell a grouped child from its lead. It must be
// reparsed from the Pi file, and later appends must keep the child's ID.
func TestPiChildCallIdentitySurvivesCacheAndAppend(t *testing.T) {
	claude, _ := setup(t)
	pi := filepath.Join(filepath.Dir(claude), "pi")
	copyTree(t, "testdata/pi-subagents", pi)
	const lead = "01a1d480-175f-7297-b482-4707b3e6e44c"
	const child = "01a1d480-2447-77e7-b4d4-1747dc3bd17c"
	var source file
	for _, f := range piFiles() {
		if filepath.Base(f.path) == "session.jsonl" {
			source = f
			break
		}
	}
	if source.path == "" {
		t.Fatal("Pi child file not discovered")
	}
	original := readCalls(source)
	if len(original.Calls) != 2 {
		t.Fatalf("fixture calls: %+v", original.Calls)
	}
	// Emulate the old shard: a valid, unchanged source and a continuation
	// and calls that predate the child's source identity.
	old := original.clone()
	old.Pi.SourceSession = ""
	for i := range old.Calls {
		old.Calls[i].SourceSession = ""
	}
	if err := os.Remove(callCachePath(source.path)); err != nil {
		t.Fatal(err)
	}
	oldDir := filepath.Join(filepath.Dir(CachePath()), "calls-v16")
	if err := os.MkdirAll(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(oldDir, hashHead(source.path)+".gob"))
	if err != nil {
		t.Fatal(err)
	}
	if !encodeCalls(out, old, 0) {
		t.Fatal("write old call shard")
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	resetCalls()
	check := func(label string, calls []Call, want int) {
		t.Helper()
		if len(calls) != want {
			t.Fatalf("%s: got %d calls, want %d", label, len(calls), want)
		}
		for _, c := range calls {
			if c.Session != lead || c.SourceSession != child {
				t.Errorf("%s: call lost lead or child identity: %+v", label, c)
			}
		}
	}
	check("rebuild after v16", readCalls(source).Calls, 2)
	resetCalls()
	st := loadCalls(source)
	if st == nil || st.Pi == nil || st.Pi.SourceSession != child {
		t.Fatalf("disk continuation lost child: %+v", st)
	}
	check("disk shard", st.Calls, 2)

	appendText(t, source.path, `{"type":"message","id":"new-call","timestamp":"2026-11-13T10:42:16.000Z","message":{"role":"assistant","provider":"my-custom-gateway","model":"deepseek/deepseek-flash","usage":{"input":100,"output":10,"cacheRead":0,"cacheWrite":0}}}`+"\n")
	if !stat(&source) {
		t.Fatal("stat child after append")
	}
	check("appended after disk reload", readCalls(source).Calls, 3)
	check("warm cache", readCalls(source).Calls, 3)
	resetCalls()
	check("restarted cache", readCalls(source).Calls, 3)

	for _, c := range Calls(time.Time{}) {
		if strings.HasSuffix(c.File, "session.jsonl") && (c.Session != lead || c.SourceSession != child) {
			t.Errorf("listed call lost lead or child identity: %+v", c)
		}
	}
}
