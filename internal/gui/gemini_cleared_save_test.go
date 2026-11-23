package gui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The editor can clear a saved Gemini URL while keeping the same key and
// OpenAI-compatible URL, including on an older AI Studio configuration.
func TestSaveKeepsGeminiCleared(t *testing.T) {
	sandboxHome(t)
	if err := provider.Save(provider.Provider{
		ID: "google", Preset: "google", Key: "AIza-k",
		Chat: provider.AIStudioChat, Gemini: provider.AIStudioGemini,
	}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/provider/save", strings.NewReader(
		`{"id":"google","name":"Google Gemini","preset":"google","chat":"`+provider.AIStudioChat+`","gemini":""}`)))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	got, err := provider.Find("google")
	if err != nil {
		t.Fatal(err)
	}
	if got.Gemini != "" || got.Chat != provider.AIStudioChat || got.Key != "AIza-k" {
		t.Fatalf("after clearing Gemini in the editor: gemini %q, chat %q, key kept %v", got.Gemini, got.Chat, got.Key == "AIza-k")
	}
}
