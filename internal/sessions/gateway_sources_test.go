package sessions

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestGatewaySourcesRespectDeletionCutoffs(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-3 * time.Hour)
	for _, item := range []struct {
		agent, text string
		at          time.Time
	}{
		{"one", "one old", at},
		{"two", "two old", at.Add(30 * time.Minute)},
		{"one", "one new", at.Add(time.Hour)},
		{"two", "two new", at.Add(2 * time.Hour)},
	} {
		if err := SaveGatewayTurn(GatewayTurn{Agent: item.agent, Session: "cutoff", Time: item.at,
			Input: []Part{{Role: "user", Kind: "text", Text: item.text}}}); err != nil {
			t.Fatal(err)
		}
	}
	sources := []GatewaySource{{Agent: "one"}, {Agent: "one", After: at}, {Agent: "two", After: at.Add(45 * time.Minute)}}
	tr, err := GatewayTranscriptSources(sources, "cutoff")
	if err != nil || tr.Captured != 2 || len(tr.Parts) != 2 || tr.Parts[0].Text != "one new" || tr.Parts[1].Text != "two new" {
		t.Fatalf("cutoff transcript: %+v, %v", tr, err)
	}
	if _, ok, err := SearchGatewaySources(context.Background(), sources, "cutoff", NeedleOf("old")); err != nil || ok {
		t.Fatalf("deleted text was searchable: %v %v", ok, err)
	}
	title := GatewayTitlerSources()
	if got := title(sources, "cutoff"); got != "one new" {
		t.Fatalf("title after deletion: %q", got)
	}
	if got := title([]GatewaySource{{Agent: "one"}, {Agent: "two"}}, "cutoff"); got != "one old" {
		t.Fatalf("title after cutoff removed: %q", got)
	}
}

func TestGatewaySourcesExactRecordedIdentity(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-2 * time.Hour)
	turn := GatewayTurn{Agent: "two", Session: "s", Time: at,
		Output: []Part{{Role: "assistant", Kind: "text", Text: "legitimate"}}}
	if err := SaveGatewayTurn(turn); err != nil {
		t.Fatal(err)
	}
	// A foreign identity in another source's folder must not be accepted
	// just because that foreign identity was also requested.
	dir := filepath.Join(gatewayDir(), at.UTC().Format(time.DateOnly), gatewayIdentity("one", "s"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	turn.Output[0].Text = "misfiled"
	b, err := json.Marshal(turn)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "old.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := GatewayTranscriptOf([]string{"one", "two"}, "s")
	if err != nil || got.Captured != 1 || len(got.Parts) != 1 || got.Parts[0].Text != "legitimate" {
		t.Fatalf("accepted a foreign turn: %+v, %v", got, err)
	}
}

func TestGatewaySourcesDeleteThroughDateLink(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	last := time.Now().Add(-2 * time.Hour)
	turn := GatewayTurn{Agent: "one", Session: "s", Time: last,
		Output: []Part{{Role: "assistant", Kind: "text", Text: "saved"}}}
	if err := SaveGatewayTurn(turn); err != nil {
		t.Fatal(err)
	}
	day := filepath.Join(gatewayDir(), last.UTC().Format(time.DateOnly))
	target := filepath.Join(t.TempDir(), "recordings")
	if err := os.Rename(day, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, day); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	tr, err := DeleteGateway("one", "s", "", last)
	if err != nil || len(tr.Items) != 1 {
		t.Fatalf("delete linked recording: %+v, %v", tr, err)
	}
	if _, err := Restore(tr.Key); err != nil {
		t.Fatal(err)
	}
	got, err := GatewayTranscript("one", "s")
	if err != nil || got.Captured != 1 {
		t.Fatalf("restore linked recording: %+v, %v", got, err)
	}
}

func TestGatewaySourcesClearPreservesUnknownRecoveryData(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	last := time.Now().Add(-2 * time.Hour)
	for _, agent := range []string{"one", "two"} {
		if err := SaveGatewayTurn(GatewayTurn{Agent: agent, Session: "s", Time: last,
			Output: []Part{{Role: "assistant", Kind: "text", Text: agent}}}); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := DeleteGatewayOf("mapped", "s", "", last, []string{"one", "two"})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(TrashDir(), tr.Key, "files")
	extra := filepath.Join(dir, time.Now().Add(-9*24*time.Hour).UTC().Format(time.DateOnly))
	if err := os.WriteFile(extra, []byte("unknown recovery data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PruneGatewayConversations(time.Now()); err == nil {
		t.Fatal("unknown recovery data was silently skipped during pruning")
	}
	if err := SetGatewayRecording(false, true); err == nil {
		t.Fatal("unknown recovery data was silently skipped during clear")
	}
	if b, err := os.ReadFile(extra); err != nil || string(b) != "unknown recovery data" {
		t.Fatalf("unknown recovery data lost: %q, %v", b, err)
	}
	if !HasGatewayConversations() {
		t.Fatal("unknown recovery data was reported as empty")
	}
	if _, err := Restore(tr.Key); err == nil {
		t.Fatal("restore discarded unknown recovery data")
	}
}

func TestGatewaySourcesPrunePreservesUnknownManifest(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	last := time.Now().Add(-2 * time.Hour)
	if err := SaveGatewayTurn(GatewayTurn{Agent: "one", Session: "s", Time: last,
		Output: []Part{{Role: "assistant", Kind: "text", Text: "keep"}}}); err != nil {
		t.Fatal(err)
	}
	tr, err := DeleteGateway("one", "s", "", last)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(TrashDir(), tr.Key)
	path := filepath.Join(dir, manifest)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	fields["future_recovery_data"] = json.RawMessage(`{"keep":true}`)
	b, err = json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	oldDir := filepath.Join(gatewayDir(), time.Now().Add(-9*24*time.Hour).UTC().Format(time.DateOnly), "other")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(oldDir, "turns.jsonl")
	if err := os.WriteFile(oldFile, []byte("expired"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PruneGatewayConversations(time.Now().Add(10 * 24 * time.Hour)); err == nil {
		t.Fatal("unknown recovery metadata was silently skipped")
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("unrelated expired recording was not pruned: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "files", tr.Items[0].Name, "turns.jsonl")); err != nil {
		t.Fatalf("recording with unknown metadata was lost: %v", err)
	}
	if _, err := Restore(tr.Key); err == nil {
		t.Fatal("unknown recovery metadata was discarded by restore")
	}
}

func TestGatewaySourcesRestorePreservesNewerHiddenMarker(t *testing.T) {
	gatewayHome(t)
	old := time.Now().Add(-4 * time.Hour)
	first, err := DeleteGateway("mapped", "s", "", old)
	if err != nil {
		t.Fatal(err)
	}
	later := old.Add(time.Hour)
	second, err := DeleteGateway("mapped", "s", "", later)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(first.Key); err != nil {
		t.Fatal(err)
	}
	if !GatewayHidden()("mapped", "s", later) {
		t.Fatal("restoring an older entry removed a newer deletion")
	}
	if _, err := Restore(second.Key); err != nil {
		t.Fatal(err)
	}
	if GatewayHidden()("mapped", "s", later) {
		t.Fatal("latest restored entry is still hidden")
	}
}

func TestGatewaySourcesHiddenIdentityIsExact(t *testing.T) {
	gatewayHome(t)
	last := time.Now().Add(-2 * time.Hour)
	if _, err := DeleteGateway("one|two", "three", "", last); err != nil {
		t.Fatal(err)
	}
	hidden := GatewayHidden()
	if !hidden("one|two", "three", last) || hidden("one", "two|three", last) {
		t.Fatal("different agent and session identities shared a hidden marker")
	}
}

func TestGatewaySourcesUnreadableTrashIsNotEmpty(t *testing.T) {
	gatewayHome(t)
	if err := os.MkdirAll(TrashDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(TrashDir(), gatewayTrash), []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !HasGatewayConversations() {
		t.Fatal("unreadable trash was treated as empty")
	}
	if err := PruneGatewayConversations(time.Now()); err == nil {
		t.Fatal("unreadable trash was silently skipped")
	}
}

func TestGatewaySourcesTranscriptTitleAndSearch(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-4 * time.Hour)
	question := Part{Role: "user", Kind: "text", Text: "first question"}
	answer := Part{Role: "assistant", Kind: "text", Text: "first answer"}
	later := GatewayTurn{Agent: "client-a", Session: "same", Time: at.Add(time.Minute),
		Input:  []Part{question, answer, {Role: "user", Kind: "text", Text: "next question"}},
		Output: []Part{{Role: "assistant", Kind: "text", Text: "next answer"}}}
	earlier := GatewayTurn{Agent: "client-b", Session: "same", Time: at,
		Input: []Part{question}, Output: []Part{answer}}
	other := GatewayTurn{Agent: "client-c", Session: "same", Time: at.Add(2 * time.Minute),
		Input: []Part{{Role: "user", Kind: "text", Text: "unrelated content"}}}
	for _, turn := range []GatewayTurn{later, earlier, other} {
		if err := SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
	}
	agents := []string{"client-a", "client-b", "client-a"}
	tr, err := GatewayTranscriptOf(agents, "same")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range tr.Parts {
		got = append(got, p.Text)
	}
	want := []string{"first question", "first answer", "next question", "next answer"}
	if tr.Captured != 2 || !reflect.DeepEqual(got, want) {
		t.Fatalf("merged transcript = %+v, want %v", tr, want)
	}
	if title := GatewayTitlerFor()(agents, "same"); title != "first question" {
		t.Fatalf("earliest title = %q", title)
	}
	if hit, ok, err := SearchGatewayOf(context.Background(), agents, "same", NeedleOf("next answer")); err != nil || !ok || hit.Match != "next answer" {
		t.Fatalf("search = %+v, %v, %v", hit, ok, err)
	}
	if _, ok, err := SearchGatewayOf(context.Background(), agents, "same", NeedleOf("unrelated content")); err != nil || ok {
		t.Fatalf("search included another identity: %v, %v", ok, err)
	}
	if tr, err := GatewayTranscriptOf([]string{"Client-A"}, "same"); err != nil || tr.Captured != 0 {
		t.Fatalf("agent identity was not exact: %+v, %v", tr, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := SearchGatewayOf(ctx, agents, "same", "next"); err != context.Canceled {
		t.Fatalf("cancelled search: %v", err)
	}
}

func TestGatewaySourcesTitleDoesNotHideUnreadableSource(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-2 * time.Hour)
	turn := GatewayTurn{Agent: "one", Session: "s", Time: at,
		Input: []Part{{Role: "user", Kind: "text", Text: "known title"}}}
	if err := SaveGatewayTurn(turn); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(gatewayDir(), at.UTC().Format(time.DateOnly), gatewayIdentity("two", "s"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "turns.jsonl"), []byte("{broken}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agents := []string{"one", "two"}
	if got := GatewayTitlerFor()(agents, "s"); got != "" {
		t.Fatalf("unreadable source was ignored; title %q might not be earliest", got)
	}
	if _, err := GatewayTranscriptOf(agents, "s"); err == nil {
		t.Fatal("unreadable source was ignored by the transcript")
	}
}

func TestGatewaySourcesTitleOrdersRecordsAndRefreshes(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-3 * time.Hour)
	turn := GatewayTurn{Agent: "one", Session: "s", Time: at.Add(2 * time.Minute),
		Input: []Part{{Role: "user", Kind: "text", Text: "later title"}}}
	if err := SaveGatewayTurn(turn); err != nil {
		t.Fatal(err)
	}
	title := GatewayTitlerFor()
	if got := title([]string{"one", "two"}, "s"); got != "later title" {
		t.Fatal(got)
	}
	// A request can finish and append after another with a later timestamp.
	turn.Time = at
	turn.Input[0].Text = "earlier title"
	if err := SaveGatewayTurn(turn); err != nil {
		t.Fatal(err)
	}
	if got := title([]string{"one", "two"}, "s"); got != "earlier title" {
		t.Fatalf("cached title after an earlier append = %q", got)
	}
	legacy := GatewayTurn{Agent: "two", Session: "s", Time: at.Add(-time.Minute),
		Input: []Part{{Role: "user", Kind: "text", Text: "legacy title"}}}
	dir := filepath.Join(gatewayDir(), legacy.Time.UTC().Format(time.DateOnly), gatewayIdentity("two", "s"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "turn.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := title([]string{"one", "two"}, "s"); got != "legacy title" {
		t.Fatalf("legacy file's earlier title = %q", got)
	}
}

func TestGatewaySourcesTranscriptLimitIsShared(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-4 * time.Hour)
	for i := range gatewayReadMax + 12 {
		turn := GatewayTurn{Agent: []string{"one", "two"}[i%2], Session: "s", Time: at.Add(time.Duration(i) * time.Second),
			Output: []Part{{Role: "assistant", Kind: "text", Text: fmt.Sprint(i)}}}
		if err := SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := GatewayTranscriptOf([]string{"one", "two"}, "s")
	if err != nil || !tr.Cut || tr.Captured != gatewayReadMax || len(tr.Parts) != gatewayReadMax || tr.Parts[0].Text != "12" || tr.Parts[len(tr.Parts)-1].Text != "139" {
		t.Fatalf("shared limit: %+v, %v", tr, err)
	}
}

func TestGatewaySourcesDeletePruneRestore(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	last := time.Now().Add(-2 * time.Hour)
	old := time.Now().Add(-9 * 24 * time.Hour).UTC().Format(time.DateOnly)
	for _, agent := range []string{"one", "two", "other"} {
		if err := SaveGatewayTurn(GatewayTurn{Agent: agent, Session: "s", Time: last,
			Output: []Part{{Role: "assistant", Kind: "text", Text: agent}}}); err != nil {
			t.Fatal(err)
		}
		if agent != "other" {
			dir := filepath.Join(gatewayDir(), old, gatewayIdentity(agent, "s"))
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "turns.jsonl"), []byte("{}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	tr, err := DeleteGatewayOf("mapped", "s", "title", last, []string{"one", "two", "one"})
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Items) != 4 || len(Trash()) != 1 || !GatewayHidden()("mapped", "s", last) {
		t.Fatalf("delete = %+v, trash = %+v", tr, Trash())
	}
	if got, err := GatewayTranscriptOf([]string{"one", "two"}, "s"); err != nil || got.Captured != 0 {
		t.Fatalf("deleted text remains: %+v, %v", got, err)
	}
	if got, err := GatewayTranscript("other", "s"); err != nil || got.Captured != 1 {
		t.Fatalf("unrelated agent changed: %+v, %v", got, err)
	}
	if err := PruneGatewayConversations(time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, item := range tr.Items {
		_, err := os.Stat(filepath.Join(TrashDir(), tr.Key, "files", item.Name))
		if strings.HasPrefix(item.Name, old) {
			if !os.IsNotExist(err) {
				t.Fatalf("expired source %s retained: %v", item.Name, err)
			}
		} else if err != nil {
			t.Fatalf("recent source %s lost: %v", item.Name, err)
		}
	}
	if _, err := Restore(tr.Key); err != nil {
		t.Fatal(err)
	}
	if GatewayHidden()("mapped", "s", last) {
		t.Fatal("restored session remains hidden")
	}
	got, err := GatewayTranscriptOf([]string{"one", "two"}, "s")
	if err != nil || got.Captured != 2 {
		t.Fatalf("restored transcript: %+v, %v", got, err)
	}
}

func TestGatewaySourcesRestoreConflictAndValidation(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	last := time.Now().Add(-2 * time.Hour)
	for _, agent := range []string{"one", "two"} {
		if err := SaveGatewayTurn(GatewayTurn{Agent: agent, Session: "s", Time: last,
			Output: []Part{{Role: "assistant", Kind: "text", Text: agent}}}); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := DeleteGatewayOf("mapped", "s", "", last, []string{"one", "two"})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(TrashDir(), tr.Key)
	bad := tr
	bad.GatewayAgents = []string{"one", "intruder"}
	if err := writeManifest(dir, bad); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(tr.Key); err == nil {
		t.Fatal("restored an identity absent from the source list")
	}
	if err := writeManifest(dir, tr); err != nil {
		t.Fatal(err)
	}
	conflict := tr.Items[1].From
	if err := os.MkdirAll(conflict, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(tr.Key); err == nil {
		t.Fatal("restored despite a conflicting source")
	}
	for _, item := range tr.Items {
		if _, err := os.Stat(filepath.Join(dir, "files", item.Name)); err != nil {
			t.Fatalf("failed restore lost %s: %v", item.Name, err)
		}
	}
	if !GatewayHidden()("mapped", "s", last) {
		t.Fatal("failed restore unhid the session")
	}
	if err := os.RemoveAll(conflict); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(tr.Key); err != nil {
		t.Fatal(err)
	}
}

func TestGatewaySourcesHiddenWriteFailureRollsBack(t *testing.T) {
	for _, stage := range []string{"delete", "restore"} {
		t.Run(stage, func(t *testing.T) {
			gatewayHome(t)
			if err := SetGatewayRecording(true, false); err != nil {
				t.Fatal(err)
			}
			last := time.Now().Add(-2 * time.Hour)
			for _, agent := range []string{"one", "two"} {
				if err := SaveGatewayTurn(GatewayTurn{Agent: agent, Session: "s", Time: last,
					Output: []Part{{Role: "assistant", Kind: "text", Text: agent}}}); err != nil {
					t.Fatal(err)
				}
			}
			var tr Trashed
			var hidden []byte
			var err error
			if stage == "restore" {
				tr, err = DeleteGatewayOf("mapped", "s", "", last, []string{"one", "two"})
				if err != nil {
					t.Fatal(err)
				}
				hidden, err = os.ReadFile(gatewayHiddenPath())
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(gatewayHiddenPath()); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Mkdir(gatewayHiddenPath(), 0o700); err != nil {
				t.Fatal(err)
			}
			if stage == "delete" {
				_, err = DeleteGatewayOf("mapped", "s", "", last, []string{"one", "two"})
			} else {
				_, err = Restore(tr.Key)
			}
			if err == nil {
				t.Fatal("operation accepted an unwritable hidden marker")
			}
			got, readErr := GatewayTranscriptOf([]string{"one", "two"}, "s")
			if readErr != nil {
				t.Fatal(readErr)
			}
			want := 2
			if stage == "restore" {
				want = 0
			}
			if got.Captured != want {
				t.Fatalf("failed %s left %d recordings, want %d", stage, got.Captured, want)
			}
			if err := os.Remove(gatewayHiddenPath()); err != nil {
				t.Fatal(err)
			}
			if stage == "restore" {
				if err := os.WriteFile(gatewayHiddenPath(), hidden, 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := Restore(tr.Key); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
