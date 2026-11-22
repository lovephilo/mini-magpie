package sessions

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const trashPiLead = "01a1d480-175f-7297-b482-4707b3e6e44c"
const trashPiSub = "01a1d480-2447-77e7-b4d4-1747dc3bd17c"

type piGatewayRecoveryFixture struct {
	files       map[string][]byte
	projections map[string]GatewayDeletion
	at          time.Time
}

func newPiGatewayRecoveryFixture(t *testing.T) piGatewayRecoveryFixture {
	t.Helper()
	setup(t)
	gatewayHome(t)
	copyTree(t, "testdata/pi-subagents", PiDir())
	at := time.Now().Add(-2 * time.Hour)
	files := map[string][]byte{}
	for _, f := range piFiles() {
		b, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatal(err)
		}
		files[f.path] = b
		if err := os.Chtimes(f.path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if len(files) != 2 {
		t.Fatalf("Pi fixture files: %v", files)
	}
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	projections := map[string]GatewayDeletion{}
	for _, id := range []string{trashPiLead, trashPiSub} {
		projections[id] = GatewayDeletion{ID: id, Last: at, Agents: []string{"pi", "bridge"}}
		for _, agent := range []string{"pi", "bridge"} {
			if err := SaveGatewayTurn(GatewayTurn{Agent: agent, Session: id, Time: at, Input: []Part{{Role: "user", Kind: "text", Text: agent + id}}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return piGatewayRecoveryFixture{files: files, projections: projections, at: at}
}

func (f piGatewayRecoveryFixture) nativePresent(t *testing.T, present bool) {
	t.Helper()
	for path, want := range f.files {
		got, err := os.ReadFile(path)
		if present && (err != nil || !bytes.Equal(got, want)) {
			t.Fatalf("native file %s changed: %v", path, err)
		}
		if !present && !os.IsNotExist(err) {
			t.Fatalf("native file %s unexpectedly present: %v", path, err)
		}
	}
}

func (f piGatewayRecoveryFixture) recordings(t *testing.T, want int) {
	t.Helper()
	for _, id := range []string{trashPiLead, trashPiSub} {
		got, err := GatewayTranscriptOf([]string{"pi", "bridge"}, id)
		if err != nil || got.Captured != want {
			t.Fatalf("%s recordings: %+v, %v, want %d", id, got, err, want)
		}
	}
}

func TestPiGatewayTrashRefusesActiveNativeFile(t *testing.T) {
	f := newPiGatewayRecoveryFixture(t)
	for path := range f.files {
		if err := os.Chtimes(path, time.Now(), time.Now()); err != nil {
			t.Fatal(err)
		}
		break
	}
	if _, err := DeleteWithGateway("pi", trashPiLead, f.projections); !errors.Is(err, ErrActive) {
		t.Fatalf("active Pi file delete: %v", err)
	}
	f.nativePresent(t, true)
	f.recordings(t, 2)
	if len(Trash()) != 0 || GatewayHidden()("pi", trashPiLead, f.at) {
		t.Fatal("refused delete changed trash or hidden markers")
	}
}

func TestPiGatewayTrashPurgeKeepsProjectionsHidden(t *testing.T) {
	f := newPiGatewayRecoveryFixture(t)
	entry, err := DeleteWithGateway("pi", trashPiLead, f.projections)
	if err != nil {
		t.Fatal(err)
	}
	if err := Purge(entry.Key); err != nil {
		t.Fatal(err)
	}
	f.nativePresent(t, false)
	f.recordings(t, 0)
	if len(Trash()) != 0 {
		t.Fatal("purged entry remains in the trash")
	}
	for _, id := range []string{trashPiLead, trashPiSub} {
		for _, source := range []string{"pi", "bridge"} {
			if !GatewayHidden()(source, id, f.at) {
				t.Fatalf("purged projection %s/%s is visible", source, id)
			}
		}
	}
}

func TestPiGatewayTrashHiddenWriteFailureRollsBack(t *testing.T) {
	for _, stage := range []string{"delete", "restore"} {
		t.Run(stage, func(t *testing.T) {
			f := newPiGatewayRecoveryFixture(t)
			var entry Trashed
			var hidden []byte
			var err error
			if stage == "restore" {
				entry, err = DeleteWithGateway("pi", trashPiLead, f.projections)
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
				_, err = DeleteWithGateway("pi", trashPiLead, f.projections)
			} else {
				_, err = Restore(entry.Key)
			}
			if err == nil {
				t.Fatal("unwritable hidden markers were accepted")
			}
			f.nativePresent(t, stage == "delete")
			if stage == "delete" {
				f.recordings(t, 2)
				if len(Trash()) != 0 {
					t.Fatalf("failed delete left trash: %+v", Trash())
				}
			} else {
				f.recordings(t, 0)
				if got := Trash(); len(got) != 1 || got[0].Key != entry.Key {
					t.Fatalf("failed restore lost entry: %+v", got)
				}
			}
			if err := os.Remove(gatewayHiddenPath()); err != nil {
				t.Fatal(err)
			}
			if stage == "restore" {
				if err := os.WriteFile(gatewayHiddenPath(), hidden, 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := Restore(entry.Key); err != nil {
					t.Fatal(err)
				}
				f.nativePresent(t, true)
				f.recordings(t, 2)
			}
		})
	}
}

func TestPiGatewayTrashClearAndExpiryKeepNativeFiles(t *testing.T) {
	for _, action := range []string{"clear", "expire"} {
		t.Run(action, func(t *testing.T) {
			f := newPiGatewayRecoveryFixture(t)
			entry, err := DeleteWithGateway("pi", trashPiLead, f.projections)
			if err != nil {
				t.Fatal(err)
			}
			if !HasGatewayConversations() {
				t.Fatal("trashed recordings were not counted")
			}
			if action == "clear" {
				err = SetGatewayRecording(false, true)
			} else {
				err = PruneGatewayConversations(time.Now().Add(10 * 24 * time.Hour))
			}
			if err != nil {
				t.Fatal(err)
			}
			if HasGatewayConversations() {
				t.Fatal("trashed gateway recordings remain")
			}
			if _, err := Restore(entry.Key); err != nil {
				t.Fatal(err)
			}
			f.nativePresent(t, true)
			f.recordings(t, 0)
		})
	}
}

func TestPiGatewayTrashPreservesEarlierDeletion(t *testing.T) {
	f := newPiGatewayRecoveryFixture(t)
	earlier, err := DeleteGateway("bridge", trashPiLead, "", f.at)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := DeleteWithGateway("pi", trashPiLead, f.projections)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(entry.Key); err != nil {
		t.Fatal(err)
	}
	if !GatewayHidden()("bridge", trashPiLead, f.at) {
		t.Fatal("restoring Pi erased another deletion's marker")
	}
	if GatewayHidden()("pi", trashPiLead, f.at) {
		t.Fatal("Pi's own marker remained")
	}
	if tr, err := GatewayTranscript("bridge", trashPiLead); err != nil || tr.Captured != 0 {
		t.Fatalf("earlier deleted source reappeared: %+v %v", tr, err)
	}
	if _, err := Restore(earlier.Key); err != nil {
		t.Fatal(err)
	}
	f.recordings(t, 2)
}

func TestPiGatewayTrashUnknownRecoveryDataIsPreserved(t *testing.T) {
	f := newPiGatewayRecoveryFixture(t)
	entry, err := DeleteWithGateway("pi", trashPiLead, f.projections)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(TrashDir(), entry.Key, manifest)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var note map[string]any
	if err := json.Unmarshal(original, &note); err != nil {
		t.Fatal(err)
	}
	groups := note["gateway_sessions"].([]any)
	groups[0].(map[string]any)["future_recovery_data"] = "keep"
	changed, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	before := append([]moved(nil), entry.Items...)
	for _, group := range entry.GatewaySessions {
		before = append(before, group.Items...)
	}
	if _, err := Restore(entry.Key); err == nil {
		t.Fatal("unknown recovery field was discarded")
	}
	if err := SetGatewayRecording(false, true); err == nil {
		t.Fatal("unknown recovery field was ignored during clear")
	}
	f.nativePresent(t, false)
	for _, item := range before {
		if _, err := os.Lstat(filepath.Join(TrashDir(), entry.Key, "files", item.Name)); err != nil {
			t.Fatalf("recovery item %s lost: %v", item.Name, err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || !reflect.DeepEqual(got, changed) {
		t.Fatalf("recovery note changed: %v", err)
	}
}
