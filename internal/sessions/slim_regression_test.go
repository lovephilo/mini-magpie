package sessions

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestPiSubagentDeleteRestoreAndGatewayIdentity(t *testing.T) {
	claude, _ := setup(t)
	gatewayHome(t)
	pi := filepath.Join(filepath.Dir(claude), "pi")
	copyTree(t, "testdata/pi-subagents", pi)

	const lead = "01a1d480-175f-7297-b482-4707b3e6e44c"
	const sub = "01a1d480-2447-77e7-b4d4-1747dc3bd17c"
	files := piFiles()
	if len(files) != 2 {
		t.Fatalf("Pi files: %v, want lead and subagent", files)
	}
	old := time.Now().Add(-2 * time.Hour)
	contents := make(map[string][]byte, len(files))
	for _, f := range files {
		b, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatal(err)
		}
		contents[f.path] = b
		if err := os.Chtimes(f.path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	list := List(0)
	if len(list) != 1 || list[0].ID != lead || !slices.Contains(list[0].Subs, sub) {
		t.Fatalf("Pi listing: %+v", list)
	}
	ids := NativeIDs(map[string]bool{"pi": true})["pi"]
	if !ids[lead] || !ids[sub] {
		t.Fatalf("native Pi identities: %v", ids)
	}
	merged := MergeExternal(list, []ExternalSession{
		{Agent: "pi", ID: lead}, {Agent: "pi", ID: sub}, {Agent: "example-plugin", ID: sub},
	})
	if len(merged) != 2 {
		t.Fatalf("gateway merge duplicated a Pi identity or lost a plugin: %+v", merged)
	}

	trashed, err := Delete("pi", lead)
	if err != nil {
		t.Fatal(err)
	}
	for path := range contents {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("session file still present after delete: %s: %v", path, err)
		}
	}
	if _, err := Restore(trashed.Key); err != nil {
		t.Fatal(err)
	}
	for path, want := range contents {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != string(want) {
			t.Fatalf("restored file %s differs: %v", path, err)
		}
	}
	list = List(0)
	if len(list) != 1 || list[0].ID != lead || !slices.Contains(list[0].Subs, sub) || list[0].Resume == "" {
		t.Fatalf("restored Pi listing: %+v", list)
	}
}

func TestPiDeleteRestoresRelativeSessionDir(t *testing.T) {
	setup(t)
	gatewayHome(t)
	t.Chdir(t.TempDir())
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")
	writeFile(t, filepath.Join(PiDir(), "settings.json"), `{"sessionDir":"relative-sessions"}`)
	const id = "01a1343b-0000-7000-8000-000000000077"
	path := filepath.Join("relative-sessions", "2026-01-01_"+id+".jsonl")
	content := `{"type":"session","version":3,"id":"` + id + `","timestamp":"2026-01-01T00:00:00Z","cwd":"/work"}` + "\n"
	writeFile(t, path, content)
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	Reset()
	trashed, err := Delete("pi", id)
	if err != nil {
		t.Fatal(err)
	}
	if len(trashed.Items) != 1 || !filepath.IsAbs(trashed.Items[0].From) {
		t.Fatalf("trashed relative path: %+v", trashed.Items)
	}
	if _, err := Restore(trashed.Key); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != content {
		t.Fatalf("restored Pi session: %q, %v", b, err)
	}
}

func TestPiFilesShareOneListing(t *testing.T) {
	setup(t)
	dir := filepath.Join(PiDir(), "sessions", "work")
	writeFile(t, filepath.Join(dir, "2026-01-01_a.jsonl"), "{}\n")
	done := OneListing()
	defer done()
	if got := piFiles(); len(got) != 1 {
		t.Fatalf("first listing: %v", got)
	}
	writeFile(t, filepath.Join(dir, "2026-01-02_b.jsonl"), "{}\n")
	if got := piFiles(); len(got) != 1 {
		t.Fatalf("listing changed during a shared read: %v", got)
	}
	done()
	if got := piFiles(); len(got) != 2 {
		t.Fatalf("listing after the read: %v", got)
	}
}

func TestOldNativeTrashCanBeRestoredAndPurged(t *testing.T) {
	gatewayHome(t)
	makeEntry := func(name string) (string, string) {
		t.Helper()
		dir := filepath.Join(TrashDir(), "claude", name)
		if err := os.MkdirAll(filepath.Join(dir, "files"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "files", "0-session.jsonl"), []byte("old session"), 0o600); err != nil {
			t.Fatal(err)
		}
		destination := filepath.Join(t.TempDir(), name, "session.jsonl")
		note := Trashed{Agent: "claude", ID: name, Items: []moved{{From: destination, Name: "0-session.jsonl"}}}
		if err := writeManifest(dir, note); err != nil {
			t.Fatal(err)
		}
		return "claude/" + name, destination
	}
	key, path := makeEntry("restore")
	if _, err := Restore(key); err != nil {
		t.Fatalf("restore old trash entry: %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "old session" {
		t.Fatalf("restored old file: %q, %v", b, err)
	}
	key, _ = makeEntry("purge")
	if err := Purge(key); err != nil {
		t.Fatalf("purge old trash entry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(TrashDir(), "claude", "purge")); !os.IsNotExist(err) {
		t.Fatalf("trash entry still present: %v", err)
	}
}

func TestOldNativeTrashKeepsFilesWhenRestoreCannotProceed(t *testing.T) {
	gatewayHome(t)
	occupied := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(occupied, []byte("existing session"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, destination string
	}{
		{"occupied", occupied},
		{"foreign-path", `C:\Users\old\session.jsonl`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "foreign-path" && filepath.IsAbs(tc.destination) {
				t.Skip("path is local to this operating system")
			}
			dir := filepath.Join(TrashDir(), "claude", tc.name)
			if err := os.MkdirAll(filepath.Join(dir, "files"), 0o700); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "files", "0-session.jsonl")
			if err := os.WriteFile(file, []byte("old session"), 0o600); err != nil {
				t.Fatal(err)
			}
			note := Trashed{Agent: "claude", ID: tc.name, Items: []moved{{From: tc.destination, Name: "0-session.jsonl"}}}
			if err := writeManifest(dir, note); err != nil {
				t.Fatal(err)
			}
			if _, err := Restore("claude/" + tc.name); err == nil {
				t.Fatal("restore accepted an unavailable destination")
			}
			if b, err := os.ReadFile(file); err != nil || string(b) != "old session" {
				t.Fatalf("trashed file changed: %q, %v", b, err)
			}
			if _, err := os.Stat(filepath.Join(dir, manifest)); err != nil {
				t.Fatalf("trash entry lost: %v", err)
			}
		})
	}
	if b, err := os.ReadFile(occupied); err != nil || string(b) != "existing session" {
		t.Fatalf("occupied destination changed: %q, %v", b, err)
	}
}

// Older trash entries can contain recovery data beside their manifest. A
// generic restore cannot consume it and must not delete it with the note.
func TestOldNativeTrashKeepsAdditionalRecoveryData(t *testing.T) {
	gatewayHome(t)
	dir := filepath.Join(TrashDir(), "grok", "old")
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "files", "0-session.jsonl")
	if err := os.WriteFile(file, []byte("old session"), 0o600); err != nil {
		t.Fatal(err)
	}
	attachment := filepath.Join(dir, "grok_search.json")
	if err := os.WriteFile(attachment, []byte(`[{"cols":["session_id"],"vals":["old"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "session.jsonl")
	note := Trashed{Agent: "grok", ID: "old", Items: []moved{{From: destination, Name: "0-session.jsonl"}}}
	if err := writeManifest(dir, note); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore("grok/old"); err == nil {
		t.Fatal("restored a session whose additional recovery data cannot be handled")
	}
	for _, path := range []string{file, attachment, filepath.Join(dir, manifest)} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("recovery data %s was lost: %v", path, err)
		}
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("destination changed: %v", err)
	}
}

func TestOldNativeTrashKeepsUnrecordedRecoveryData(t *testing.T) {
	gatewayHome(t)
	for _, kind := range []string{"manifest", "file"} {
		t.Run(kind, func(t *testing.T) {
			dir := filepath.Join(TrashDir(), "codex", kind)
			if err := os.MkdirAll(filepath.Join(dir, "files"), 0o700); err != nil {
				t.Fatal(err)
			}
			main := filepath.Join(dir, "files", "0-session.jsonl")
			if err := os.WriteFile(main, []byte("old session"), 0o600); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(t.TempDir(), "session.jsonl")
			note := Trashed{Agent: "codex", ID: kind, Items: []moved{{From: destination, Name: "0-session.jsonl"}}}
			if err := writeManifest(dir, note); err != nil {
				t.Fatal(err)
			}
			if kind == "manifest" {
				b, err := os.ReadFile(filepath.Join(dir, manifest))
				if err != nil {
					t.Fatal(err)
				}
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(b, &fields); err != nil {
					t.Fatal(err)
				}
				fields["codex_catalog"] = json.RawMessage(`[{"db":"codex.db","cols":["id"],"vals":[{"s":"old"}]}]`)
				b, err = json.Marshal(fields)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, manifest), b, 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(filepath.Join(dir, "files", "1-subagent.jsonl"), []byte("old subagent"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(filepath.Join(dir, manifest))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Restore("codex/" + kind); err == nil {
				t.Fatal("restore accepted unrecorded recovery data")
			}
			if b, err := os.ReadFile(filepath.Join(dir, manifest)); err != nil || string(b) != string(before) {
				t.Fatalf("manifest changed: %q, %v", b, err)
			}
			if _, err := os.Stat(main); err != nil {
				t.Errorf("trashed session lost: %v", err)
			}
			if kind == "file" {
				if _, err := os.Stat(filepath.Join(dir, "files", "1-subagent.jsonl")); err != nil {
					t.Errorf("unrecorded subagent lost: %v", err)
				}
			}
			if _, err := os.Stat(destination); !os.IsNotExist(err) {
				t.Fatalf("destination changed: %v", err)
			}
		})
	}
}

func TestGatewayTrashKeepsUnrecordedFiles(t *testing.T) {
	gatewayHome(t)
	const agent, id = "example-plugin", "old-session"
	last := time.Now().Add(-2 * time.Hour)
	trashed, err := DeleteGateway(agent, id, "old session", last)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(TrashDir(), trashed.Key)
	extra := filepath.Join(dir, "files", "2026-01-01")
	if err := os.WriteFile(extra, []byte("unrecorded conversation"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(trashed.Key); err == nil {
		t.Fatal("restore accepted an unrecorded conversation")
	}
	if b, err := os.ReadFile(extra); err != nil || string(b) != "unrecorded conversation" {
		t.Fatalf("unrecorded conversation lost: %q, %v", b, err)
	}
	if !GatewayHidden()(agent, id, last) {
		t.Fatal("failed restore removed the hidden marker")
	}
}

// Earlier versions marked a forgotten local session as a gateway trash
// entry. Restoring that note must remove its existing hidden marker.
func TestOldForgottenSessionCanBeRestored(t *testing.T) {
	gatewayHome(t)
	const agent, id = "legacy-agent", "old-session"
	last := time.Now().Add(-2 * time.Hour)
	trashed, err := DeleteGateway(agent, id, "old session", last)
	if err != nil {
		t.Fatal(err)
	}
	// Earlier versions did not store a trash key with a hidden marker.
	if err := writeHidden([]hiddenGateway{{Agent: agent, ID: id, Last: last}}); err != nil {
		t.Fatal(err)
	}
	trashed.Forgot = true
	dir := filepath.Join(TrashDir(), trashed.Key)
	if err := writeManifest(dir, trashed); err != nil {
		t.Fatal(err)
	}
	if !GatewayHidden()(agent, id, last) {
		t.Fatal("old session was not hidden")
	}
	if rows := Trash(); len(rows) != 1 || rows[0].Key != trashed.Key || !rows[0].Forgot {
		t.Fatalf("old trash entry: %+v", rows)
	}
	if _, err := Restore(trashed.Key); err != nil {
		t.Fatal(err)
	}
	if GatewayHidden()(agent, id, last) {
		t.Fatal("restored old session is still hidden")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("restored trash entry still present: %v", err)
	}
}

func TestPluginGatewaySessionRecordingAndManagement(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const agent, id = "example-plugin", "plugin-session"
	last := time.Now().Add(-2 * time.Hour)
	if err := SaveGatewayTurn(GatewayTurn{Agent: agent, Session: id, Time: last,
		Input:  []Part{{Role: "user", Kind: "text", Text: "plugin question"}},
		Output: []Part{{Role: "assistant", Kind: "text", Text: "plugin answer"}},
	}); err != nil {
		t.Fatal(err)
	}
	off := func() bool { return true }
	OwnOff.Store(&off)
	t.Cleanup(func() { OwnOff.Store(nil) })
	rows := MergeExternal(nil, []ExternalSession{{Agent: agent, ID: id, Last: last}})
	if len(rows) != 1 || !rows[0].Gateway || rows[0].Resume != "" {
		t.Fatalf("plugin gateway projection: %+v", rows)
	}
	if title := GatewayTitle(agent, id); title != "plugin question" {
		t.Fatalf("plugin gateway title: %q", title)
	}
	if _, ok, err := SearchGateway(context.Background(), agent, id, NeedleOf("plugin answer")); err != nil || !ok {
		t.Fatalf("search plugin gateway transcript: %v, %v", ok, err)
	}
	trashed, err := DeleteGateway(agent, id, "plugin question", last)
	if err != nil {
		t.Fatal(err)
	}
	if !GatewayHidden()(agent, id, last) {
		t.Fatal("deleted plugin gateway session is still visible")
	}
	if _, err := Restore(trashed.Key); err != nil {
		t.Fatal(err)
	}
	if GatewayHidden()(agent, id, last) {
		t.Fatal("restored plugin gateway session remains hidden")
	}
	transcript, err := GatewayTranscript(agent, id)
	if err != nil || len(transcript.Parts) != 2 {
		t.Fatalf("restored plugin transcript: %+v, %v", transcript, err)
	}
}
