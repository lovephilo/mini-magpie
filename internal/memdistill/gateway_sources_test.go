package memdistill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

const learningSessionID = "shared-history"

type gatewayLearningFixture struct {
	t    *testing.T
	sb   *sandbox
	sent []string
}

func newGatewayLearningFixture(t *testing.T) *gatewayLearningFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	sb := newSandbox(t)
	list, read = listed, sessions.TranscriptOf
	sb.at = time.Now()
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sessions.SetGatewayRecording(false, true) })
	on(t, "")
	return &gatewayLearningFixture{t: t, sb: sb}
}

func (f *gatewayLearningFixture) mapClients(clients ...string) {
	f.t.Helper()
	cfg := settings.Load()
	cfg.ClientAgents = make(map[string]string)
	for _, client := range clients {
		cfg.ClientAgents[client] = "pi"
	}
	if err := settings.Save(cfg); err != nil {
		f.t.Fatal(err)
	}
}

func (f *gatewayLearningFixture) add(agent string, at time.Time, messages ...string) {
	f.t.Helper()
	var input []sessions.Part
	for _, message := range messages {
		input = append(input, sessions.Part{Role: "user", Kind: "text", Text: message})
	}
	turn := sessions.GatewayTurn{Agent: agent, Session: learningSessionID, Time: at, Status: 200,
		Input: input, Output: []sessions.Part{{Role: "assistant", Kind: "text", Text: "done"}}}
	if err := sessions.SaveGatewayTurn(turn); err != nil {
		f.t.Fatal(err)
	}
	usage.Append(usage.Record{Time: at, Agent: agent, Session: learningSessionID, Provider: "p", Model: "m", Input: 10, Output: 2, Status: 200})
}

func (f *gatewayLearningFixture) run() Result {
	f.t.Helper()
	complete := func(_ context.Context, _, _, _, user string) (string, error) {
		f.sent = append(f.sent, user)
		return "[]", nil
	}
	res, err := Run(context.Background(), "auto/m", complete)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

// A source joined to an already learned gateway session may be older than
// its other source. It must still be learned, without resending the one
// already read, and splitting the mapping must not send it again.
func TestGatewayLearningFollowsOriginalSources(t *testing.T) {
	f := newGatewayLearningFixture(t)
	const first, second = "bridge-one", "bridge-two"
	f.mapClients(first)
	f.add(first, f.sb.at.Add(-time.Hour), "first-source first", "first-source second")
	if res := f.run(); res.Read != 1 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "first-source first") {
		t.Fatalf("first source: %+v %q", res, f.sent)
	}
	f.add(second, f.sb.at.Add(-2*time.Hour), "older-source first", "older-source second")
	f.mapClients(first, second)
	if res := f.run(); res.Read != 1 || len(f.sent) != 2 || !strings.Contains(f.sent[1], "older-source first") || strings.Contains(f.sent[1], "first-source") {
		t.Fatalf("merged source: %+v %q", res, f.sent)
	}
	f.mapClients(first)
	if res := f.run(); res.Read != 0 || len(f.sent) != 2 {
		t.Fatalf("unmapped source was read twice: %+v %q", res, f.sent)
	}
	f.add(second, f.sb.at.Add(-40*time.Minute), "fresh-source first", "fresh-source second")
	f.mapClients(first, second)
	if res := f.run(); res.Read != 1 || len(f.sent) != 3 || !strings.Contains(f.sent[2], "older-source first") || !strings.Contains(f.sent[2], "fresh-source first") || strings.Contains(f.sent[2], "first-source") {
		t.Fatalf("continued source: %+v %q", res, f.sent)
	}
	if res := f.run(); res.Read != 0 || len(f.sent) != 3 {
		t.Fatalf("unchanged source was read twice: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningSkipsLegacyDeletedTurnsAfterNewRequest(t *testing.T) {
	f := newGatewayLearningFixture(t)
	const agent = "legacy-resumed"
	at := f.sb.at.Add(-2 * time.Hour)
	f.mapClients(agent)
	f.add(agent, at, "deleted first", "deleted second")
	marker, err := json.Marshal([]map[string]any{{"agent": "pi", "id": learningSessionID, "last": at}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings.Dir(), "gateway-sessions-hidden.json"), marker, 0o600); err != nil {
		t.Fatal(err)
	}
	f.add(agent, at.Add(time.Hour), "new first", "new second")
	if res := f.run(); res.Read != 1 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "new first") || strings.Contains(f.sent[0], "deleted first") {
		t.Fatalf("learned deleted history after new request: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningDoesNotResendSharedHistory(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.mapClients("history-first")
	f.add("history-first", f.sb.at.Add(-time.Hour), "shared first", "shared second")
	if res := f.run(); res.Read != 1 {
		t.Fatalf("initial read: %+v", res)
	}
	f.add("history-second", f.sb.at.Add(-2*time.Hour), "shared first", "shared second", "new first", "new second")
	f.mapClients("history-first", "history-second")
	if res := f.run(); res.Read != 1 || len(f.sent) != 2 || !strings.Contains(f.sent[1], "new first") || strings.Contains(f.sent[1], "shared first") || strings.Contains(f.sent[1], "shared second") {
		t.Fatalf("merged shared history: %+v %q", res, f.sent)
	}
	state, err := os.ReadFile(Path())
	if err != nil || strings.Contains(string(state), "shared first") || strings.Contains(string(state), "new first") {
		t.Fatalf("learning state contains conversation text: %s (%v)", state, err)
	}
}

func TestGatewayLearningKeepsSharedHistoryMarksWhenSourcesSplit(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.mapClients("split-first")
	f.add("split-first", f.sb.at.Add(-time.Hour), "shared first", "shared second")
	if res := f.run(); res.Read != 1 {
		t.Fatalf("initial read: %+v", res)
	}
	f.add("split-second", f.sb.at.Add(-2*time.Hour), "shared first", "shared second", "new first")
	f.mapClients("split-first", "split-second")
	if res := f.run(); res.Read != 0 || len(f.sent) != 1 {
		t.Fatalf("one new turn should stay pending: %+v %q", res, f.sent)
	}
	f.mapClients("split-first")
	if res := f.run(); res.Read != 0 || len(f.sent) != 1 {
		t.Fatalf("splitting resent shared history: %+v %q", res, f.sent)
	}
	f.add("split-second", f.sb.at.Add(-40*time.Minute), "shared first", "shared second", "new first", "new second")
	if res := f.run(); res.Read != 1 || len(f.sent) != 2 || !strings.Contains(f.sent[1], "new first") || !strings.Contains(f.sent[1], "new second") || strings.Contains(f.sent[1], "shared first") {
		t.Fatalf("continued pending source: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningHashesOnlySentText(t *testing.T) {
	var parts []sessions.Part
	for i := range 12 {
		parts = append(parts, sessions.Part{Role: "user", Kind: "text", Text: fmt.Sprintf("%02d-", i) + strings.Repeat(string(rune('a'+i)), 3997)})
	}
	text, turns, hashes := transcript(sessions.Transcript{Parts: parts})
	if turns != len(parts) || !strings.Contains(text, "00-") || strings.Contains(text, "06-") || !strings.Contains(text, "11-") {
		t.Fatalf("unexpected long transcript: %d turns", turns)
	}
	seen := make(map[string]bool)
	for _, hash := range hashes {
		seen[hash] = true
	}
	line := func(i int) string { value, _ := transcriptLine(parts[i]); return gatewayTextHash(value) }
	if !seen[line(0)] || seen[line(6)] || !seen[line(11)] {
		t.Fatalf("fingerprints do not match sent text: %v", seen)
	}
}

// An old projected mark does not identify which merged sources were read.
// Sources joined later are also treated conservatively until they continue.
func TestGatewayLearningConservativelyKeepsLegacyMarks(t *testing.T) {
	f := newGatewayLearningFixture(t)
	const first, second, later = "legacy-one", "legacy-two", "new-client"
	firstAt := f.sb.at.Add(-time.Hour)
	f.mapClients(first, second)
	f.add(first, firstAt, "legacy first", "legacy again")
	f.add(second, f.sb.at.Add(-2*time.Hour), "ambiguous first", "ambiguous again")
	if _, err := change(func(st *State) { st.Done = map[string]time.Time{"pi/" + learningSessionID: firstAt} }); err != nil {
		t.Fatal(err)
	}
	if res := f.run(); res.Read != 0 || len(f.sent) != 0 {
		t.Fatalf("legacy conversation was resent: %+v %q", res, f.sent)
	}
	f.add(later, f.sb.at.Add(-3*time.Hour), "legacy first", "legacy again", "ambiguous first", "ambiguous again", "new first", "new again")
	f.mapClients(first, second, later)
	if _, err := Run(context.Background(), "auto/m", func(context.Context, string, string, string, string) (string, error) {
		t.Fatal("unverifiable history was sent")
		return "", nil
	}); err == nil || !strings.Contains(err.Error(), "unavailable for comparison") {
		t.Fatalf("new source after legacy mark: %v", err)
	}
	st, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	progress := st.GatewaySources[later+"/"+learningSessionID]
	if !progress.Read.IsZero() || progress.Assumed.IsZero() {
		t.Fatalf("unverified source marked as sent: %+v", progress)
	}
	f.mapClients(first, second)
	if res := f.run(); res.Read != 0 || len(f.sent) != 0 {
		t.Fatalf("split source was resent: %+v %q", res, f.sent)
	}
	f.add(later, f.sb.at.Add(-40*time.Minute), "new first", "new again", "continued first", "continued again")
	if res := f.run(); res.Read != 1 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "continued first") {
		t.Fatalf("continued source after legacy mark: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningStopsWhenLegacyHistoryCannotBeCompared(t *testing.T) {
	f := newGatewayLearningFixture(t)
	at := f.sb.at.Add(-time.Hour)
	f.mapClients("legacy-without-recording")
	usage.Append(usage.Record{Time: at, Agent: "legacy-without-recording", Session: learningSessionID, Provider: "p", Model: "m", Input: 1, Status: 200})
	if _, err := change(func(st *State) { st.Done = map[string]time.Time{"pi/" + learningSessionID: at} }); err != nil {
		t.Fatal(err)
	}
	if res := f.run(); res.Read != 0 {
		t.Fatalf("legacy source: %+v", res)
	}
	f.add("new-with-history", f.sb.at.Add(-2*time.Hour), "possibly shared first", "possibly shared second")
	f.mapClients("legacy-without-recording", "new-with-history")
	if _, err := Run(context.Background(), "auto/m", func(context.Context, string, string, string, string) (string, error) {
		t.Fatal("unverifiable history was sent")
		return "", nil
	}); err == nil || !strings.Contains(err.Error(), "unavailable for comparison") {
		t.Fatalf("unavailable legacy history: %v", err)
	}
	st, err := Load()
	if err != nil || st.Left != 1 {
		t.Fatalf("unavailable source should remain pending: %+v %v", st, err)
	}
}

func TestGatewayLearningCombinesPreviouslyUnsentShortSources(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.mapClients("short-one")
	f.add("short-one", f.sb.at.Add(-time.Hour), "one short turn")
	if res := f.run(); res.Read != 0 || len(f.sent) != 0 {
		t.Fatalf("a single turn should not be sent: %+v %q", res, f.sent)
	}
	f.add("short-two", f.sb.at.Add(-2*time.Hour), "another short turn")
	f.mapClients("short-one", "short-two")
	if res := f.run(); res.Read != 1 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "one short turn") || !strings.Contains(f.sent[0], "another short turn") {
		t.Fatalf("short sources together: %+v %q", res, f.sent)
	}
	if res := f.run(); res.Read != 0 || len(f.sent) != 1 {
		t.Fatalf("unchanged short sources were resent: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningCombinesShortSourcesAfterRemapping(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.add("separate-one", f.sb.at.Add(-time.Hour), "first separate turn")
	f.add("separate-two", f.sb.at.Add(-2*time.Hour), "second separate turn")
	if res := f.run(); res.Read != 0 || len(f.sent) != 0 {
		t.Fatalf("separate short conversations: %+v %q", res, f.sent)
	}
	f.mapClients("separate-one", "separate-two")
	if res := f.run(); res.Read != 1 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "first separate turn") || !strings.Contains(f.sent[0], "second separate turn") {
		t.Fatalf("combined short conversations: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningRetriesCombinedShortSourcesAfterFailure(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.add("short-retry-one", f.sb.at.Add(-time.Hour), "first short turn")
	f.add("short-retry-two", f.sb.at.Add(-2*time.Hour), "second short turn")
	if res := f.run(); res.Read != 0 {
		t.Fatalf("separate short conversations: %+v", res)
	}
	f.mapClients("short-retry-one", "short-retry-two")
	fail := func(context.Context, string, string, string, string) (string, error) {
		return "", errors.New("model unavailable")
	}
	if _, err := Run(context.Background(), "auto/m", fail); err == nil {
		t.Fatal("the combined conversation should have reached the model")
	}
	if res := f.run(); res.Read != 1 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "first short turn") || !strings.Contains(f.sent[0], "second short turn") {
		t.Fatalf("retry combined conversation: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningRetriesNewSourceAfterFailure(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.mapClients("learned-client")
	f.add("learned-client", f.sb.at.Add(-time.Hour), "learned first", "learned second")
	if res := f.run(); res.Read != 1 {
		t.Fatalf("initial read: %+v", res)
	}
	f.add("retry-client", f.sb.at.Add(-2*time.Hour), "retry first", "retry second")
	f.mapClients("learned-client", "retry-client")
	var failedPrompt string
	fail := func(_ context.Context, _, _, _, user string) (string, error) {
		failedPrompt = user
		return "", errors.New("model unavailable")
	}
	if _, err := Run(context.Background(), "auto/m", fail); err == nil || !strings.Contains(failedPrompt, "retry first") || strings.Contains(failedPrompt, "learned first") {
		t.Fatalf("failed source: %v %q", err, failedPrompt)
	}
	if res := f.run(); res.Read != 1 || len(f.sent) != 2 || !strings.Contains(f.sent[1], "retry first") || strings.Contains(f.sent[1], "learned first") {
		t.Fatalf("retried source: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningRetriesUnreadableRecording(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.mapClients("unreadable-client")
	f.add("unreadable-client", f.sb.at.Add(-time.Hour), "first", "second")
	dir := filepath.Join(settings.Dir(), "gateway-conversations")
	saved := dir + "-saved"
	if err := os.Rename(dir, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := os.Stat(saved); err == nil {
			_ = os.Remove(dir)
			_ = os.Rename(saved, dir)
		}
	})
	if _, err := Run(context.Background(), "auto/m", func(context.Context, string, string, string, string) (string, error) {
		t.Fatal("unreadable recording was sent")
		return "", nil
	}); err == nil || !strings.Contains(err.Error(), "read gateway session") {
		t.Fatalf("recording error: %v", err)
	}
	st, err := Load()
	if err != nil || st.Left != 1 {
		t.Fatalf("recording was marked finished: %+v %v", st, err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(saved, dir); err != nil {
		t.Fatal(err)
	}
	if res := f.run(); res.Read != 1 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "first") {
		t.Fatalf("restored recording: %+v %q", res, f.sent)
	}
}

func TestGatewayLearningExpiresUnlistedOldSourceMarks(t *testing.T) {
	sb := newSandbox(t)
	on(t, "")
	old := sb.at.Add(-31 * 24 * time.Hour)
	recent := sb.at.Add(-29 * 24 * time.Hour)
	if _, err := change(func(st *State) {
		st.GatewayInitialized = true
		st.GatewaySources = map[string]GatewaySourceProgress{
			"old/id":    {Seen: old, Read: old},
			"recent/id": {Seen: recent, Read: recent},
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), "auto/m", sb.complete); err != nil {
		t.Fatal(err)
	}
	st, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.GatewaySources["old/id"]; ok {
		t.Fatalf("old unlisted source was kept: %+v", st.GatewaySources)
	}
	if _, ok := st.GatewaySources["recent/id"]; !ok {
		t.Fatalf("recent source was forgotten: %+v", st.GatewaySources)
	}
}

func TestGatewayLearningRetainsOlderSourceInActiveGroup(t *testing.T) {
	f := newGatewayLearningFixture(t)
	f.mapClients("older-client")
	f.add("older-client", f.sb.at.Add(-2*time.Hour), "old first", "old second")
	if res := f.run(); res.Read != 1 {
		t.Fatalf("initial read: %+v", res)
	}
	if _, err := change(func(st *State) { st.Since = f.sb.at.Add(-time.Hour) }); err != nil {
		t.Fatal(err)
	}
	if res := f.run(); res.Read != 0 || len(f.sent) != 1 {
		t.Fatalf("older source outside the shorter range: %+v %q", res, f.sent)
	}
	f.add("recent-client", f.sb.at.Add(-40*time.Minute), "recent first", "recent second")
	f.mapClients("older-client", "recent-client")
	if res := f.run(); res.Read != 1 || len(f.sent) != 2 || strings.Contains(f.sent[1], "old first") {
		t.Fatalf("new source in shorter range: %+v %q", res, f.sent)
	}
	if res := f.run(); res.Read != 0 || len(f.sent) != 2 {
		t.Fatalf("old source was read twice: %+v %q", res, f.sent)
	}
}
