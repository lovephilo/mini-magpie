package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/sessions"
)

func TestSessionsListIsAsLongAsTheCount(t *testing.T) {
	h := sandboxHome(t)
	const n = sessions.Limit + 5
	base := time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%08d-1111-2222-3333-444444444444", i)
		writePiSession(t, h, id, "/work", "claude-sonnet-5", fmt.Sprintf("hi %d", i), "done", "", base.Add(time.Duration(i)*time.Second), 10, 2)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionRoutes(mux, folderOnly{})
	get := func(q string) []struct {
		ID   string `json:"id"`
		When int64  `json:"t"`
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/sessions"+q, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body)
		}
		var out struct {
			Sessions []struct {
				ID   string `json:"id"`
				When int64  `json:"t"`
			} `json:"sessions"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Sessions
	}
	all := get("")
	if len(all) != n {
		t.Fatalf("the list holds %d sessions, want %d (every one of them)", len(all), n)
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].When < all[i].When {
			t.Fatalf("not newest first at %d: %d before %d", i, all[i-1].When, all[i].When)
		}
	}
	if few := get("?limit=5"); len(few) != 5 {
		t.Fatalf("?limit=5 gave %d sessions, want 5", len(few))
	}
	if over := get("?limit=" + fmt.Sprint(sessions.Limit+1)); len(over) != sessions.Limit+1 {
		t.Fatalf("?limit=%d gave %d, want %d", sessions.Limit+1, len(over), sessions.Limit+1)
	}
}
