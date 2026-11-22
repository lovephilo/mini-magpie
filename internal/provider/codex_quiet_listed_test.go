package provider

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Codex's idle check reads each sessions folder in one listing on macOS,
// and answers as the walk with an lstat() a file does: a file written
// within d deep in an old day folder is not quiet, older ones are, and a
// folder that can't be read is not quiet either.
func TestCodexSessionsQuietListed(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "sessions")
	now := time.Now()
	old := now.Add(-time.Hour)
	write := func(rel string, at time.Time) string {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}
	both := func(want bool, what string) {
		t.Helper()
		if got := codexSessionsQuietFor(home, now, time.Minute); got != want {
			t.Fatalf("%s: quiet %v, want %v", what, got, want)
		}
		got, ok := codexSessionsQuietListed(root, now, time.Minute)
		if runtime.GOOS == "darwin" && !ok {
			t.Fatalf("%s: no one-listing read on macOS", what)
		}
		if ok && got != want {
			t.Fatalf("%s: listed quiet %v, want %v", what, got, want)
		}
	}
	both(true, "no sessions folder")
	for _, day := range []string{"2026/09/01", "2026/10/30", "2026/11/11"} {
		write(day+"/rollout-a.jsonl", old)
		write(day+"/rollout-b.jsonl", old)
	}
	write("2026/11/11/notes.txt", now)
	both(true, "only old sessions, a new file that is no session")
	resumed := write("2026/09/01/rollout-c.jsonl", now)
	both(false, "a session in an old day folder written just now")
	if err := os.Chtimes(resumed, old, old); err != nil {
		t.Fatal(err)
	}
	both(true, "that session an hour old")

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	locked := filepath.Join(root, "2026", "08")
	if err := os.MkdirAll(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	if codexSessionsQuietFor(home, now, time.Minute) {
		t.Fatal("a folder that can't be read: quiet")
	}
	if _, ok := codexSessionsQuietListed(root, now, time.Minute); ok {
		t.Fatal("a folder that can't be read: the one-listing read answered for it")
	}
}

// The idle check reads a file's latest write time while it is still open.
// On Windows a folder listing may still show the time it was opened.
func TestCodexSessionHeldOpenReadAtItsOwnTime(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions", "2026", "11", "06")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "rollout-2026-11-06T09-00-00-held.jsonl")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("{}\n"); err != nil {
		t.Fatal(err)
	}
	opened := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, opened, opened); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{}\n"); err != nil {
		t.Fatal(err)
	}
	if codexSessionsQuietFor(home, time.Now(), time.Minute) {
		t.Fatal("a session Codex wrote to just now, held open: quiet")
	}
}

func TestCodexSessionsQuietFor(t *testing.T) {
	home := t.TempDir()
	now := time.Now()
	if !codexSessionsQuietFor(home, now, time.Minute) {
		t.Fatal("no sessions folder: not quiet")
	}
	dir := filepath.Join(home, "sessions", "2026", "10", "30")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "rollout-x.jsonl")
	if err := os.WriteFile(f, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if codexSessionsQuietFor(home, now, time.Minute) {
		t.Fatal("a session written just now counts quiet")
	}
	old := now.Add(-5 * time.Minute)
	if err := os.Chtimes(f, old, old); err != nil {
		t.Fatal(err)
	}
	if !codexSessionsQuietFor(home, now, time.Minute) {
		t.Fatal("a session last written 5 minutes ago: not quiet")
	}
}
