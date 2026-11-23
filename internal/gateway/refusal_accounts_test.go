package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/usage"
)

// OpenAI's safety filter refusing a Codex turn, as the ChatGPT backend said
// it to Koohoko (#248): a 400 invalid_request_error with code bio_policy.
const bioPolicy = `{"error":{"type":"invalid_request_error","code":"bio_policy","message":"This content was flagged for possible biological risk. If this seems wrong, try rephrasing your request.","param":null}}`

// chatgptRefusing stands in for the ChatGPT backend with acct-1's turns
// refused by refuse, and every other account answering "pong"; it notes
// the accounts asked.
func chatgptRefusing(t *testing.T, tried *[]string, refuse func(w http.ResponseWriter), also ...string) {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		acct := r.Header.Get("chatgpt-account-id")
		*tried = append(*tried, acct)
		if acct == "acct-1" || slices.Contains(also, acct) {
			refuse(w)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			`data: {"type":"response.created","response":{"id":"r1","model":"gpt-5.5"}}`,
			`data: {"type":"response.output_text.delta","delta":"pong"}`,
			`data: {"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":7,"output_tokens":1}}}`))
	}))
	t.Cleanup(up.Close)
	was := provider.CodexBase
	provider.CodexBase = up.URL + "/backend-api/codex"
	t.Cleanup(func() { provider.CodexBase = was })
}

// codexAskOn is codexPost, on the given server.
func codexAskOn(s *Server, body string) (int, string) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", CodexPath+"/responses", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer chatgpt-token")
	req.Header.Set("chatgpt-account-id", "acct-1")
	s.Handler().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

var refusing400 = func(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(400)
	io.WriteString(w, bioPolicy)
}

// A Codex subscription with two accounts in order: the first's safety
// filter refuses the turn — a 400 bio_policy, a stream failing with it, or
// Responses' own error event — and the second is asked and answers, both
// tries on the Routing page, neither account set aside (#248). Before, the
// 400 went to Codex with the second account never asked.
func TestPolicyRefusalMovesToNextAccount(t *testing.T) {
	for _, x := range []struct {
		name   string
		refuse func(w http.ResponseWriter)
	}{
		{"status 400", refusing400},
		{"response.failed", func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, sse(`data: {"type":"response.created","response":{"id":"r0"}}`,
				`data: {"type":"response.failed","response":{"id":"r0","status":"failed","error":{"code":"bio_policy","message":"This content was flagged for possible biological risk."}}}`))
		}},
		{"error event", func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, sse(`data: {"type":"response.created","response":{"id":"r0"}}`,
				`data: {"type":"error","code":"bio_policy","message":"This content was flagged for possible biological risk.","param":null}`))
		}},
	} {
		t.Run(x.name, func(t *testing.T) {
			codexSignedIn(t, "spare@example.com")
			if err := provider.SetRouting("codex", provider.Ordered); err != nil {
				t.Fatal(err)
			}
			var tried []string
			chatgptRefusing(t, &tried, x.refuse)
			s := New()
			code, body := codexAskOn(s, `{"model":"gpt-5.5","stream":true,"input":"ping"}`)
			if code != 200 || !strings.Contains(body, "pong") || strings.Contains(body, "bio_policy") {
				t.Fatalf("status %d: %s", code, body)
			}
			if strings.Join(tried, ",") != "acct-1,acct-2" {
				t.Fatalf("tried %v", tried)
			}
			r := lastRoute(s)
			if len(r.Tries) != 2 || r.Tries[0].Fail != failRefused || r.Tries[0].Rest != nil || r.Tries[0].Status != 400 ||
				!strings.Contains(r.Tries[0].Error, "bio_policy") || r.Tries[1].Status != 200 || r.Status != 200 {
				t.Fatalf("tries: %+v", r.Tries)
			}
			for _, c := range []string{"codex", "codex@me@example.com", "codex@spare@example.com"} {
				if _, ok := restOf(c); ok {
					t.Fatalf("%s set aside by a refusal", c)
				}
			}
		})
	}
}

// With every account refusing, Codex is told the turn was refused, as a 400
// naming the vendor's reason, once each was asked, every try on the
// Routing page and none of them set aside.
func TestPolicyRefusalNobodyLeft(t *testing.T) {
	codexSignedIn(t, "spare@example.com")
	if err := provider.SetRouting("codex", provider.Ordered); err != nil {
		t.Fatal(err)
	}
	var tried []string
	chatgptRefusing(t, &tried, refusing400, "acct-2")
	s := New()
	code, body := codexAskOn(s, `{"model":"gpt-5.5","stream":true,"input":"ping"}`)
	if code != 400 || !strings.Contains(body, "refused this request") || !strings.Contains(body, "bio_policy") || strings.Join(tried, ",") != "acct-1,acct-2" {
		t.Fatalf("status %d: %s (tried %v)", code, body, tried)
	}
	r := lastRoute(s)
	if len(r.Tries) != 2 || r.Status != 400 {
		t.Fatalf("tries: %+v", r.Tries)
	}
	for _, try := range r.Tries {
		if try.Fail != failRefused || try.Rest != nil {
			t.Fatalf("tries: %+v", r.Tries)
		}
	}
	if _, ok := restOf("codex@spare@example.com"); ok {
		t.Fatal("the last account set aside by a refusal")
	}
}

// Codex with only its own sign-in has its turn relayed as it came, the
// ChatGPT backend's 400 with it.
func TestPolicyRefusalOneAccountRelayed(t *testing.T) {
	codexSignedIn(t)
	var tried []string
	chatgptRefusing(t, &tried, refusing400)
	code, body := codexAskOn(New(), `{"model":"gpt-5.5","stream":true,"input":"ping"}`)
	if code != 400 || !strings.Contains(body, "bio_policy") || len(tried) != 1 {
		t.Fatalf("status %d: %s (tried %v)", code, body, tried)
	}
}

// Koohoko's own setup (#248): a routing group with a Codex model first; its
// account's 400 bio_policy goes on to the group's next member, a Claude
// model, rather than to Codex.
func TestPolicyRefusalMovesToNextGroupMember(t *testing.T) {
	codexSignedIn(t)
	sticks.Lock()
	sticks.m = map[string]stick{}
	sticks.Unlock()
	var tried []string
	chatgptRefusing(t, &tried, refusing400)
	b := &scripted{replies: []reply{{200, "text/event-stream", anthropicAnswer}}}
	scriptedOn(t, "b", provider.Anthropic, b)
	refusalGroup(t, "codex/gpt-5.5", "b/m")
	s := New()
	code, body := codexAskOn(s, `{"model":"group/g","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	if code != 200 || !strings.Contains(body, "from b") || len(tried) != 1 || b.n != 1 {
		t.Fatalf("status %d: %s (codex %v, b %d)", code, body, tried, b.n)
	}
	r := lastRoute(s)
	if len(r.Tries) != 2 || r.Tries[0].Fail != failRefused || r.Tries[0].Rest != nil || r.Tries[1].Status != 200 {
		t.Fatalf("tries: %+v", r.Tries)
	}
}

// A keyed Anthropic provider with two keys in order, asked by Codex over a
// stream: Claude's stop_reason "refusal" on the first key, with nothing
// said, is answered by the second, both tries on the Routing page.
func TestClaudeRefusalMovesToNextKey(t *testing.T) {
	fresh(t)
	var keys []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		k := r.Header.Get("x-api-key") + r.Header.Get("Authorization")
		keys = append(keys, k)
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(k, "k1") {
			io.WriteString(w, anthropicRefusal)
			return
		}
		io.WriteString(w, anthropicAnswer)
	}))
	defer up.Close()
	if err := provider.Save(provider.Provider{ID: "a", Name: "A", Models: []string{"m"}, Anthropic: up.URL, Routing: provider.Ordered,
		Key: "k1", Keys: []provider.KeyAccount{{Key: "k2"}}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := sendTo(s, "/v1/responses", `{"model":"a/m","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	if code != 200 || !strings.Contains(body, "from b") || len(keys) != 2 {
		t.Fatalf("status %d: %s (keys %v)", code, body, keys)
	}
	r := lastRoute(s)
	if len(r.Tries) != 2 || r.Tries[0].Fail != failRefused || r.Tries[0].Rest != nil || r.Tries[1].Status != 200 {
		t.Fatalf("tries: %+v", r.Tries)
	}
	recs := usage.Load(time.Time{})
	if len(recs) != 2 || recs[0].ProviderKeyID != provider.KeyID("k1") || recs[1].ProviderKeyID != provider.KeyID("k2") {
		t.Fatalf("refusal and answer must keep their own keys: %+v", recs)
	}
}

// Which errors are the safety filter's, and which are the request's own.
func TestPolicyRefusalShapes(t *testing.T) {
	for body, want := range map[string]bool{
		bioPolicy: true,
		`{"type":"invalid_request_error","code":"bio_policy","message":"flagged"}`:                                                           true,
		`{"error":{"code":"cyber_policy","message":"x"}}`:                                                                                    true,
		`{"error":{"code":"content_filter","message":"The response was filtered","innererror":{"code":"ResponsibleAIPolicyViolation"}}}`:     true,
		`{"error":{"code":"invalid_prompt","message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy."}}`: true,
		`{"error":{"code":"invalid_prompt","message":"Invalid prompt: missing field"}}`:                                                      false,
		`{"error":{"type":"invalid_request_error","message":"max_tokens: too large"}}`:                                                       false,
		`not json`: false,
	} {
		if _, got := policyRefusal([]byte(body)); got != want {
			t.Errorf("%s: %v", body, got)
		}
	}
}
