package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

const piTrashLead = "01a1d480-175f-7297-b482-4707b3e6e44c"
const piTrashSub = "01a1d480-2447-77e7-b4d4-1747dc3bd17c"

type piGatewayTrashFixture struct {
	mux        *http.ServeMux
	native     map[string][]byte
	recordings map[string][]byte
	ledger     []byte
}

func piGatewayTrashFiles(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err == nil {
			files[path] = data
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func newPiGatewayTrashFixture(t *testing.T, active bool) piGatewayTrashFixture {
	t.Helper()
	home := sandboxHome(t)
	pi := filepath.Join(home, ".pi", "agent")
	copyTree(t, filepath.Join("..", "sessions", "testdata", "pi-subagents"), pi)
	native := piGatewayTrashFiles(t, pi)
	old := time.Now().Add(-2 * time.Hour)
	for path := range native {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	s := settings.Load()
	s.ClientAgents = map[string]string{"bridge-one": "pi", "bridge-two": "pi"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{piTrashLead, piTrashSub} {
		for _, agent := range []string{"pi", "bridge-one", "bridge-two"} {
			at := old
			if active && id == piTrashSub && agent == "bridge-two" {
				at = time.Now()
			}
			usage.Append(usage.Record{Time: at, Agent: agent, Session: id, Provider: "fake", Model: "m", Input: 10, Status: http.StatusOK})
			if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Time: at, Agent: agent, Session: id,
				Input: []sessions.Part{{Role: "user", Kind: "text", Text: agent + " " + id}}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Another client can use the same ID without belonging to Pi.
	usage.Append(usage.Record{Time: old, Agent: "other-client", Session: piTrashSub, Provider: "fake", Model: "m", Input: 10, Status: http.StatusOK})
	if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Time: old, Agent: "other-client", Session: piTrashSub,
		Input: []sessions.Part{{Role: "user", Kind: "text", Text: "unrelated session"}}}); err != nil {
		t.Fatal(err)
	}
	ledger, err := os.ReadFile(usage.Path())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	return piGatewayTrashFixture{mux: mux, native: native, recordings: piGatewayTrashFiles(t, filepath.Join(settings.Dir(), "gateway-conversations")), ledger: ledger}
}

func (f piGatewayTrashFixture) call(method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func (f piGatewayTrashFixture) delete(t *testing.T, wantActive bool) {
	t.Helper()
	w := f.call("POST", "/api/sessions/delete", `{"agent":"pi","ids":["`+piTrashLead+`"]}`)
	var result struct {
		Deleted []string `json:"deleted"`
		Refused []struct {
			Active bool `json:"active"`
		} `json:"refused"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s: %v", w.Code, w.Body, err)
	}
	if wantActive {
		if len(result.Deleted) != 0 || len(result.Refused) != 1 || !result.Refused[0].Active {
			t.Fatalf("active subagent accepted: %s", w.Body)
		}
	} else if len(result.Deleted) != 1 || result.Deleted[0] != piTrashLead || len(result.Refused) != 0 {
		t.Fatalf("delete refused: %s", w.Body)
	}
}

func (f piGatewayTrashFixture) restore(t *testing.T, key string, ok bool) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"key": key})
	if err != nil {
		t.Fatal(err)
	}
	w := f.call("POST", "/api/sessions/restore", string(body))
	if (w.Code == http.StatusOK) != ok {
		t.Fatalf("restore: %d %s, success wanted %v", w.Code, w.Body, ok)
	}
}

func TestPiGatewayTrashThroughSessionAPI(t *testing.T) {
	f := newPiGatewayTrashFixture(t, false)
	w := f.call("GET", "/api/sessions/manage?agent=pi", "")
	var initial struct {
		Sessions []sessions.Session `json:"sessions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &initial); err != nil || w.Code != http.StatusOK || len(initial.Sessions) != 1 || initial.Sessions[0].ID != piTrashLead || initial.Sessions[0].Gateway {
		t.Fatalf("Pi main/subagent grouping: %d %s: %v", w.Code, w.Body, err)
	}
	f.delete(t, false)
	trash := sessions.Trash()
	if len(trash) != 1 || trash[0].ID != piTrashLead {
		t.Fatalf("expected a single Pi recovery entry: %+v", trash)
	}
	for path := range f.native {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("Pi file still present: %s: %v", path, err)
		}
	}
	for _, id := range []string{piTrashLead, piTrashSub} {
		for _, agent := range []string{"pi", "bridge-one", "bridge-two"} {
			tr, err := sessions.GatewayTranscript(agent, id)
			if err != nil || tr.Captured != 0 {
				t.Fatalf("deleted recording %s/%s: %+v, %v", agent, id, tr, err)
			}
		}
	}
	for _, path := range []string{"/api/sessions?limit=20", "/api/sessions/manage?agent=pi"} {
		w := f.call("GET", path, "")
		var out struct {
			Sessions []sessions.Session `json:"sessions"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s: %v", path, w.Code, w.Body, err)
		}
		for _, row := range out.Sessions {
			if row.Agent == "pi" && (row.ID == piTrashLead || row.ID == piTrashSub) {
				t.Fatalf("deleted Pi row on %s: %s", path, w.Body)
			}
		}
	}
	if b, err := os.ReadFile(usage.Path()); err != nil || !bytes.Equal(b, f.ledger) {
		t.Fatalf("usage ledger changed: %v", err)
	}
	s := settings.Load()
	s.ClientAgents = nil
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"bridge-one", "bridge-two"} {
		w := f.call("GET", "/api/sessions/manage?agent="+agent, "")
		var out struct {
			Agent    string             `json:"agent"`
			Sessions []sessions.Session `json:"sessions"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Agent == agent {
			for _, row := range out.Sessions {
				if row.ID == piTrashLead || row.ID == piTrashSub {
					t.Fatalf("deleted source reappeared after unmapping: %s", w.Body)
				}
			}
		}
	}
	if tr, err := sessions.GatewayTranscript("other-client", piTrashSub); err != nil || tr.Captured != 1 {
		t.Fatalf("unrelated recording changed: %+v, %v", tr, err)
	}
	w = f.call("GET", "/api/sessions/manage?agent=other-client", "")
	var other struct {
		Agent    string             `json:"agent"`
		Sessions []sessions.Session `json:"sessions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &other); err != nil || w.Code != http.StatusOK || other.Agent != "other-client" || len(other.Sessions) != 1 || other.Sessions[0].ID != piTrashSub {
		t.Fatalf("unrelated session changed: %d %s: %v", w.Code, w.Body, err)
	}
	f.restore(t, trash[0].Key, true)
	for path, want := range f.native {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("Pi file %s not restored: %v", path, err)
		}
	}
	if got := piGatewayTrashFiles(t, filepath.Join(settings.Dir(), "gateway-conversations")); !reflect.DeepEqual(got, f.recordings) {
		t.Fatalf("restored recordings differ: got %v, want %v", got, f.recordings)
	}
	if len(sessions.Trash()) != 0 {
		t.Fatal("restored entry is still in trash")
	}
	w = f.call("GET", "/api/sessions/manage?agent=pi", "")
	if err := json.Unmarshal(w.Body.Bytes(), &initial); err != nil || w.Code != http.StatusOK || len(initial.Sessions) != 1 || initial.Sessions[0].ID != piTrashLead || initial.Sessions[0].Gateway {
		t.Fatalf("restored Pi grouping: %d %s: %v", w.Code, w.Body, err)
	}
	for _, agent := range []string{"bridge-one", "bridge-two"} {
		w := f.call("GET", "/api/sessions/manage?agent="+agent, "")
		var out struct {
			Agent    string             `json:"agent"`
			Sessions []sessions.Session `json:"sessions"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK || out.Agent != agent || len(out.Sessions) != 2 {
			t.Fatalf("restored sources for %s: %d %s: %v", agent, w.Code, w.Body, err)
		}
	}
	if b, err := os.ReadFile(usage.Path()); err != nil || !bytes.Equal(b, f.ledger) {
		t.Fatalf("usage ledger changed after restore: %v", err)
	}
}

func TestPiGatewayTrashSingleSource(t *testing.T) {
	f := newPiGatewayTrashFixture(t, false)
	s := settings.Load()
	s.ClientAgents = nil
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	f.delete(t, false)
	trash := sessions.Trash()
	if len(trash) != 1 {
		t.Fatalf("expected one Pi recovery entry: %+v", trash)
	}
	for _, id := range []string{piTrashLead, piTrashSub} {
		if tr, err := sessions.GatewayTranscript("pi", id); err != nil || tr.Captured != 0 {
			t.Fatalf("Pi recording was not deleted: %+v, %v", tr, err)
		}
		if tr, err := sessions.GatewayTranscript("bridge-one", id); err != nil || tr.Captured != 1 {
			t.Fatalf("unmapped recording was changed: %+v, %v", tr, err)
		}
	}
	f.restore(t, trash[0].Key, true)
	if got := piGatewayTrashFiles(t, filepath.Join(settings.Dir(), "gateway-conversations")); !reflect.DeepEqual(got, f.recordings) {
		t.Fatal("single-source recordings were not restored")
	}
	for path, want := range f.native {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("native file %s not restored: %v", path, err)
		}
	}
}

func TestPiGatewayTrashRefusesActiveAndConflicts(t *testing.T) {
	t.Run("active subagent gateway request", func(t *testing.T) {
		f := newPiGatewayTrashFixture(t, true)
		f.delete(t, true)
		for path, want := range f.native {
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("active native file changed: %s: %v", path, err)
			}
		}
		if got := piGatewayTrashFiles(t, filepath.Join(settings.Dir(), "gateway-conversations")); !reflect.DeepEqual(got, f.recordings) {
			t.Fatal("active recordings changed")
		}
		if len(sessions.Trash()) != 0 {
			t.Fatal("active delete created trash")
		}
	})
	t.Run("restore conflict", func(t *testing.T) {
		f := newPiGatewayTrashFixture(t, false)
		f.delete(t, false)
		trash := sessions.Trash()
		if len(trash) != 1 {
			t.Fatalf("trash: %+v", trash)
		}
		key := trash[0].Key
		before := piGatewayTrashFiles(t, filepath.Join(sessions.TrashDir(), key))
		var nativePath string
		for path := range f.native {
			nativePath = path
			break
		}
		if err := os.WriteFile(nativePath, []byte("new native"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.restore(t, key, false)
		if got := piGatewayTrashFiles(t, filepath.Join(sessions.TrashDir(), key)); !reflect.DeepEqual(got, before) {
			t.Fatal("native conflict changed recovery data")
		}
		if got, err := os.ReadFile(nativePath); err != nil || string(got) != "new native" {
			t.Fatalf("conflicting native file changed: %q %v", got, err)
		}
		if err := os.Remove(nativePath); err != nil {
			t.Fatal(err)
		}
		var recordingPath string
		for path, data := range f.recordings {
			if bytes.Contains(data, []byte(piTrashLead)) {
				recordingPath = path
				break
			}
		}
		if recordingPath == "" {
			t.Fatal("missing fixture recording")
		}
		if err := os.MkdirAll(filepath.Dir(recordingPath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(recordingPath, []byte("new recording"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.restore(t, key, false)
		if got := piGatewayTrashFiles(t, filepath.Join(sessions.TrashDir(), key)); !reflect.DeepEqual(got, before) {
			t.Fatal("recording conflict changed recovery data")
		}
		for path := range f.native {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("recording conflict restored native file: %s: %v", path, err)
			}
		}
		if got, err := os.ReadFile(recordingPath); err != nil || string(got) != "new recording" {
			t.Fatalf("conflicting recording changed: %q %v", got, err)
		}
		if err := os.RemoveAll(filepath.Dir(recordingPath)); err != nil {
			t.Fatal(err)
		}
		f.restore(t, key, true)
		for path, want := range f.native {
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("native file %s not restored after conflict: %v", path, err)
			}
		}
		if got := piGatewayTrashFiles(t, filepath.Join(settings.Dir(), "gateway-conversations")); !reflect.DeepEqual(got, f.recordings) {
			t.Fatal("recordings not restored after conflict")
		}
	})
}
