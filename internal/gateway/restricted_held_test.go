package gateway

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A suspended Google account's error is replayed while it rests, without
// retrying the account or extending the rest. The test uses the agy-cli
// plugin through its normal provider transport.
func TestSuspendedPluginAccountKeepsItsRest(t *testing.T) {
	const suspended = `{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service. Please submit an appeal to continue using this product.","status":"PERMISSION_DENIED"}}`
	for _, affinity := range []string{"", provider.AffinityStrict} {
		t.Run("affinity="+affinity, func(t *testing.T) {
			var calls atomic.Int32
			var blocked atomic.Bool
			pid := besideFake(t, "agy-cli", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				calls.Add(1)
				if blocked.Load() {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					io.WriteString(w, suspended)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, sse(`data: {"choices":[{"delta":{"content":"hello"}}]}`,
					`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`, `data: [DONE]`))
			}))
			p, err := provider.Find(pid)
			if err != nil {
				t.Fatal(err)
			}
			p.Affinity = affinity
			if err := provider.Save(*p); err != nil {
				t.Fatal(err)
			}
			s := New()
			const session = "held-account"
			body := `{"model":"` + pid + `/fake-1","messages":[{"role":"user","content":"hi"}]}`
			if code, reply := postAs(t, s, session, body); code != http.StatusOK || !strings.Contains(reply, "hello") {
				t.Fatalf("first turn: %d %s", code, reply)
			}
			blocked.Store(true)
			check := func() {
				t.Helper()
				code, reply := postAs(t, s, session, body)
				if code != http.StatusForbidden || !strings.Contains(reply, "violation of Terms of Service") {
					t.Fatalf("suspended turn: %d %s", code, reply)
				}
				tries := lastRoute(s).Tries
				if len(tries) != 1 || tries[0].Fail != failRestricted {
					t.Fatalf("tries %+v", tries)
				}
			}
			check()
			first := lastRoute(s).Tries[0]
			if first.Rest == nil || first.Rest.Key == "" {
				t.Fatalf("restriction wasn't saved: %+v", first)
			}
			id := first.Rest.Key
			rest, ok := restOf(id)
			if !ok || rest.Why != failRestricted {
				t.Fatalf("rest %s: %+v, found %v", id, rest, ok)
			}
			for range 3 {
				check()
			}
			if count := calls.Load(); count != 2 {
				t.Fatalf("upstream received %d calls, want 2", count)
			}
			if held, ok := restOf(id); !ok || !held.Until.Equal(rest.Until) {
				t.Fatalf("rest changed from %+v to %+v", rest, held)
			}
			if !s.Unrest(id) {
				t.Fatal("could not lift the rest")
			}
			check()
			if count := calls.Load(); count != 3 {
				t.Fatalf("upstream received %d calls after lifting the rest, want 3", count)
			}
		})
	}
}

// A plain 403 without account restriction moves on to the provider's next
// account.
func TestPlain403MovesToNextAccount(t *testing.T) {
	codexSignedIn(t, "b@example.com")
	if err := provider.SetRouting("codex", provider.Ordered); err != nil {
		t.Fatal(err)
	}
	var tried []string
	chatgptRefusing(t, &tried, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"error":{"message":"Forbidden"}}`)
	})
	if code, body := postAs(t, New(), "", `{"model":"codex/gpt-5.5","messages":[{"role":"user","content":"hi"}]}`); code != 200 || strings.Join(tried, ",") != "acct-1,acct-2" {
		t.Fatalf("%d %s; asked %v", code, body, tried)
	}
}

// A request refused by the vendor's policy leaves the account available.
func TestContentRefusalStillAsksTheAccount(t *testing.T) {
	codexSignedIn(t)
	var tried []string
	chatgptRefusing(t, &tried, refusing400)
	s := New()
	for want := 1; want <= 3; want++ {
		code, body := postAs(t, s, "", `{"model":"codex/gpt-5.5","messages":[{"role":"user","content":"hi"}]}`)
		if code != http.StatusBadRequest || !strings.Contains(body, "bio_policy") || len(tried) != want {
			t.Fatalf("turn %d: %d %s, asked %v", want, code, body, tried)
		}
	}
	if rest, ok := restOf("codex@me@example.com"); ok {
		t.Fatalf("a content refusal rests the account: %+v", rest)
	}
}
