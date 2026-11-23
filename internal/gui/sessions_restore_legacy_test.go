package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

func TestRestoreOldSessionWithAdditionalData(t *testing.T) {
	home := sandboxHome(t)
	dir := filepath.Join(sessions.TrashDir(), "grok", "old")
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
	destination := filepath.Join(home, "old-session.jsonl")
	note, err := json.Marshal(map[string]any{
		"agent": "grok", "id": "old",
		"items": []map[string]string{{"From": destination, "Name": "0-session.jsonl"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.json"), note, 0o600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	sessionManageRoutes(mux, folderOnly{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/restore", bytes.NewBufferString(`{"key":"grok/old"}`)))
	var result struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusBadRequest || !strings.Contains(result.Error, "additional recovery data") {
		t.Fatalf("restore response: %d %s", w.Code, w.Body)
	}
	for _, path := range []string{file, attachment, filepath.Join(dir, "session.json")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("recovery data %s was lost: %v", path, err)
		}
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("destination changed: %v", err)
	}
}
