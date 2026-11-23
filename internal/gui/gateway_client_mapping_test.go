package gui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/gateway"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/sessions"
	"github.com/lovephilo/mini-magpie/internal/settings"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

func TestGatewayConversationAfterClientReassignment(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"reply","object":"chat.completion","model":"m","choices":[{"message":{"role":"assistant","content":"recorded answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	}))
	t.Cleanup(upstream.Close)
	if err := provider.Save(provider.Provider{ID: "fixture", Name: "Fixture", Chat: upstream.URL, Key: "k", Models: []string{"m"}}); err != nil {
		t.Fatal(err)
	}
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const first, second, id = "review-bridge", "Other-Bridge", "mapped-session"
	server := gateway.New().Handler()
	post := func(client, question string) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"model": "fixture/m", "messages": []map[string]string{{"role": "user", "content": question}}})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(body)))
		req.Header.Set("User-Agent", client+"/1")
		req.Header.Set(gateway.SessionHeader, id)
		response := httptest.NewRecorder()
		server.ServeHTTP(response, req)
		if response.Code != http.StatusOK {
			t.Fatalf("gateway: %d %s", response.Code, response.Body)
		}
	}
	post(first, "first question")
	post(second, "second question")
	for _, client := range []string{first, second} {
		if tr, err := sessions.GatewayTranscript(client, id); err != nil || tr.Captured != 1 {
			t.Fatalf("original %s recording: %+v %v", client, tr, err)
		}
	}
	s := settings.Load()
	s.ClientAgents = map[string]string{first: "pi", strings.ToLower(second): "pi"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if got, ok := usage.GatewaySessionByID(first, id, nil); !ok || got.Agent != "pi" || got.Input != 6 {
		t.Fatalf("first lookup after mapping: %+v %v", got, ok)
	}
	if got, ok := usage.GatewaySessionByID("pi", id, nil); !ok || got.Agent != "pi" || got.Input != 6 {
		t.Fatalf("mapped session missing: %+v %v", got, ok)
	}
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	response := get("/api/sessions/transcript?agent=pi&id=" + id)
	var tr sessions.Transcript
	if err := json.Unmarshal(response.Body.Bytes(), &tr); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || tr.Captured != 2 || len(tr.Parts) != 4 || tr.Parts[0].Text != "first question" || tr.Parts[2].Text != "second question" {
		t.Fatalf("mapped transcript: %d %s", response.Code, response.Body)
	}
	if w := get("/api/sessions/markdown?agent=pi&id=" + id); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "first question") || !strings.Contains(w.Body.String(), "second question") {
		t.Fatalf("mapped export: %d %s", w.Code, w.Body)
	}
	w := get("/api/sessions/manage?agent=pi")
	var list struct {
		Sessions []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Size  int64  `json:"size"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != http.StatusOK || len(list.Sessions) != 1 || list.Sessions[0].ID != id || list.Sessions[0].Title != "first question" || list.Sessions[0].Size == 0 {
		t.Fatalf("mapped session list: %d %s, %v", w.Code, w.Body, err)
	}
	if w := get("/api/sessions?limit=20"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "first question") {
		t.Fatalf("mapped session title on the Sessions page: %d %s", w.Code, w.Body)
	}
	if w := get("/api/sessions/search?agent=pi&q=second"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), id) {
		t.Fatalf("mapped search: %d %s", w.Code, w.Body)
	}
	s = settings.Load()
	s.ClientAgents = nil
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	for _, client := range []string{first, second} {
		if got, ok := usage.GatewaySessionByID(client, id, nil); !ok || got.Agent != client {
			t.Fatalf("unmapped %s session: %+v %v; settings=%v sessions=%+v", client, got, ok, settings.Load().ClientAgents, usage.GatewaySessions(time.Time{}, nil))
		}
		if tr, err := sessions.GatewayTranscript(client, id); err != nil || tr.Captured != 1 {
			t.Fatalf("unmapped %s recording: %+v %v", client, tr, err)
		}
	}
}

func TestMappedGatewaySessionDeleteAndRestore(t *testing.T) {
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const first, second, id = "review-bridge", "Other-Bridge", "old-session"
	at := time.Now().Add(-2 * time.Hour)
	for i, client := range []string{first, second} {
		last := at.Add(time.Duration(i) * time.Minute)
		usage.Append(usage.Record{Time: last, Agent: client, Session: id, Provider: "fixture", Model: "m", Input: 1, Status: http.StatusOK})
		if err := sessions.SaveGatewayTurn(sessions.GatewayTurn{Agent: client, Session: id, Time: last, Input: []sessions.Part{{Role: "user", Kind: "text", Text: client}}}); err != nil {
			t.Fatal(err)
		}
	}
	s := settings.Load()
	s.ClientAgents = map[string]string{first: "pi", strings.ToLower(second): "pi"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	sessionManageRoutes(mux, folderOnly{})
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	listed := func(agent string) bool {
		t.Helper()
		w := request("GET", "/api/sessions/manage?agent="+agent, "")
		var out struct {
			Agent    string `json:"agent"`
			Sessions []struct {
				ID string `json:"id"`
			} `json:"sessions"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK {
			t.Fatalf("manage %s: %d %s, %v", agent, w.Code, w.Body, err)
		}
		if out.Agent != agent {
			return false
		}
		for _, session := range out.Sessions {
			if session.ID == id {
				return true
			}
		}
		return false
	}
	w := request("POST", "/api/sessions/delete", `{"agent":"pi","ids":["old-session"]}`)
	var deleted struct {
		Deleted []string `json:"deleted"`
		Refused []any    `json:"refused"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &deleted); err != nil || w.Code != http.StatusOK || len(deleted.Deleted) != 1 || len(deleted.Refused) != 0 {
		t.Fatalf("delete: %d %s, %v", w.Code, w.Body, err)
	}
	if rows := sessions.Trash(); len(rows) != 1 {
		t.Fatalf("want one grouped trash entry: %+v", rows)
	}
	for _, client := range []string{first, second} {
		if tr, err := sessions.GatewayTranscript(client, id); err != nil || tr.Captured != 0 {
			t.Fatalf("deleted %s recording remains: %+v %v", client, tr, err)
		}
	}
	if listed("pi") {
		t.Fatal("deleted mapped session still listed")
	}
	if w := request("GET", "/api/sessions?limit=20", ""); w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"id":"`+id+`"`) {
		t.Fatalf("deleted session still on Sessions page: %d %s", w.Code, w.Body)
	}
	s = settings.Load()
	s.ClientAgents = nil
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	for _, client := range []string{first, second} {
		if listed(client) {
			t.Fatalf("deleted %s session reappeared after unmapping", client)
		}
	}
	rows := sessions.Trash()
	body, err := json.Marshal(map[string]string{"key": rows[0].Key})
	if err != nil {
		t.Fatal(err)
	}
	w = request("POST", "/api/sessions/restore", string(body))
	if w.Code != http.StatusOK {
		t.Fatalf("restore: %d %s", w.Code, w.Body)
	}
	for _, client := range []string{first, second} {
		if tr, err := sessions.GatewayTranscript(client, id); err != nil || tr.Captured != 1 {
			t.Fatalf("restored %s recording: %+v %v", client, tr, err)
		}
		if !listed(client) {
			t.Fatalf("restored %s session is still hidden", client)
		}
	}
	for _, client := range []string{first, second} {
		body, err := json.Marshal(map[string]any{"agent": client, "ids": []string{id}})
		if err != nil {
			t.Fatal(err)
		}
		w := request("POST", "/api/sessions/delete", string(body))
		var result struct {
			Deleted []string `json:"deleted"`
			Refused []any    `json:"refused"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Deleted) != 1 || len(result.Refused) != 0 {
			t.Fatalf("delete %s separately: %d %s, %v", client, w.Code, w.Body, err)
		}
	}
	s = settings.Load()
	s.ClientAgents = map[string]string{first: "pi", strings.ToLower(second): "pi"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if listed("pi") {
		t.Fatal("separately deleted sessions reappeared after mapping")
	}
	for _, entry := range sessions.Trash() {
		if entry.Agent == second {
			body, _ := json.Marshal(map[string]string{"key": entry.Key})
			if w := request("POST", "/api/sessions/restore", string(body)); w.Code != http.StatusOK {
				t.Fatalf("restore one source: %d %s", w.Code, w.Body)
			}
		}
	}
	if !listed("pi") {
		t.Fatal("restoring one source did not show the combined session")
	}
	w = request("POST", "/api/sessions/delete", `{"agent":"pi","ids":["old-session"]}`)
	var combined struct {
		Deleted []string `json:"deleted"`
		Refused []any    `json:"refused"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &combined); err != nil || w.Code != http.StatusOK || len(combined.Deleted) != 1 || len(combined.Refused) != 0 {
		t.Fatalf("delete combined session: %d %s, %v", w.Code, w.Body, err)
	}
	for _, entry := range sessions.Trash() {
		if entry.Agent == "pi" {
			body, _ := json.Marshal(map[string]string{"key": entry.Key})
			if w := request("POST", "/api/sessions/restore", string(body)); w.Code != http.StatusOK {
				t.Fatalf("restore combined session: %d %s", w.Code, w.Body)
			}
		}
	}
	s = settings.Load()
	s.ClientAgents = nil
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	g, ok := usage.GatewaySessionByID(first, id, nil)
	if !ok || !sessions.GatewayHidden()(first, id, g.Last) || listed(first) || !listed(second) {
		t.Fatalf("restoring the combined session changed the previously deleted source: session=%+v found=%v first=%v second=%v", g, ok, listed(first), listed(second))
	}
}
