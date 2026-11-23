package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

func modelIDs(ms []catalog.Model) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

// A Grok channel set up with a base URL lists grok-imagine-video among
// the models to talk to, where right-click → Makes… → Video marks it, not
// under Image models, where nothing could (iceloon on X): its /models
// marks no kind, and the id's "imagine" read it as an image model. It is
// no video model on its name alone (#1399).
func TestGrokChannelVideoIsMarkable(t *testing.T) {
	fresh(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"object":"list","data":[{"id":"grok-4.3"},{"id":"grok-imagine-image"},{"id":"grok-imagine-video"},{"id":"grok-imagine-video-1.5"}]}`)
	}))
	t.Cleanup(up.Close)
	p := saveFetched(t, provider.Provider{ID: "relay", Name: "Relay", Chat: up.URL + "/v1", Key: "sk-relay"})
	if got := modelIDs(Drawers(p)); !slices.Equal(got, []string{"grok-imagine-image"}) {
		t.Errorf("drawers %v", got)
	}
	if got := modelIDs(Videomakers(p)); len(got) != 0 {
		t.Errorf("videomakers %v on the name alone", got)
	}
	if chat := modelIDs(p.Available()); !slices.Contains(chat, "grok-imagine-video") || !slices.Contains(chat, "grok-imagine-video-1.5") {
		t.Errorf("grok-imagine-video not where it can be marked: %v", chat)
	}
	if err := provider.SetModelKind("relay/grok-imagine-video", "video"); err != nil {
		t.Fatal(err)
	}
	p = mustFind(t, "relay")
	if got := modelIDs(Videomakers(p)); !slices.Equal(got, []string{"grok-imagine-video"}) {
		t.Errorf("videomakers %v after marking", got)
	}
	if got := modelIDs(Drawers(p)); !slices.Equal(got, []string{"grok-imagine-image"}) {
		t.Errorf("drawers %v after marking", got)
	}
}
