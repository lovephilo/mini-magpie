package gateway

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A group routed In order tries its members in the order the user put
// them in. After the first member recovers, the next turn returns to it.
// A tool loop or Stays: Session still keeps the conversation on the member
// that already answered it. With both healthy, every request goes to the first.
func TestOrderedGroupGivesTheConversationBackToItsFirstMember(t *testing.T) {
	for _, c := range []struct {
		name     string
		keyFails bool   // the key's first answer is a 429
		routing  string // the group's
		mode     string // the group's Stays
		want     string // who answers each of the 10 requests: k the first key, s the spare
		why      string // the affinity of the first request of turn 2
	}{
		{"both healthy", false, provider.Ordered, "", "kkkkkkkkkk", "cache"},
		{"the key failed once", true, provider.Ordered, "", "ssskkkkkkk", "order"},
		{"the key failed once, Stays: Session", true, provider.Ordered, provider.AffinitySession, "ssssssssss", "session"},
		{"the key failed once, Smart", true, "", "", "ssskkkkkkk", "back"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fresh(t)
			key := &downThenUp{cacheWriter: cacheWriter{wrote: 3000}, down: c.keyFails}
			primary := httptest.NewServer(key)
			spare := httptest.NewServer(&cacheWriter{wrote: 3000})
			t.Cleanup(primary.Close)
			t.Cleanup(spare.Close)
			for _, p := range []provider.Provider{
				{ID: "relay", Name: "Relay", Key: "relay-key", Models: []string{"claude-opus-5-5"}, Anthropic: primary.URL + "/v1"},
				{ID: "spare", Name: "Spare", Key: "spare-key", Models: []string{"claude-opus-5-5"}, Anthropic: spare.URL + "/v1"},
			} {
				if err := provider.Save(p); err != nil {
					t.Fatal(err)
				}
			}
			if err := provider.SaveGroup(provider.Group{ID: "opus", Name: "opus 5.5", Routing: c.routing, Affinity: c.mode,
				Members: []string{"relay/claude-opus-5-5", "spare/claude-opus-5-5"}}); err != nil {
				t.Fatal(err)
			}
			s := New()
			h := s.Handler()
			// Claude Code's conversation: turn 1 is requests 0 to 2 (two
			// tool loops), turn 2 is 3 to 5, turn 3 is 6 to 8, turn 4 is 9
			conv := `{"role":"user","content":"fix the bug"}`
			var got strings.Builder
			for i := range 10 {
				if i == 1 && c.keyFails {
					// the key is back, its rest over
					key.mu.Lock()
					key.down = false
					key.mu.Unlock()
					restingUntil.Lock()
					for k := range restingUntil.m {
						restingUntil.m[k] = time.Now().Add(-time.Second)
					}
					restingUntil.Unlock()
				}
				body := `{"model":"group/opus","max_tokens":100,"tools":[{"name":"read","input_schema":{"type":"object"}}],"messages":[` + conv + `]}`
				r := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body))
				r.Header.Set("x-claude-code-session-id", "s-1")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				if rec.Code != 200 {
					t.Fatalf("request %d: %d %s", i, rec.Code, rec.Body)
				}
				switch out := rec.Body.String(); {
				case strings.Contains(out, "from relay-key"):
					got.WriteByte('k')
				case strings.Contains(out, "from spare-key"):
					got.WriteByte('s')
				default:
					t.Fatalf("request %d answered by nobody known: %s", i, out)
				}
				a := s.trace.routes[len(s.trace.routes)-1].Affinity
				if i == 3 && (a == nil || a.Why != c.why) {
					t.Errorf("turn 2's first request: affinity %+v, want why %q", a, c.why)
				}
				if i%3 == 2 {
					conv += `,{"role":"assistant","content":"done"},{"role":"user","content":"and ` + strconv.Itoa(i) + `"}`
				} else {
					id := "t" + strconv.Itoa(i)
					conv += `,{"role":"assistant","content":[{"type":"tool_use","id":"` + id + `","name":"read","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}]}`
				}
			}
			if want := c.want; got.String() != want {
				t.Fatalf("answered by %s, want %s (k the first key, s the spare)", got.String(), want)
			}
		})
	}
}
