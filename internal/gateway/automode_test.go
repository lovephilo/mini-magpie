package gateway

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// autoModeAsk is Claude Code's auto mode classifier's first stage as it
// sends it: its prompt asking for <block>yes</block> or <block>no</block>,
// the conversation so far as a user message, the transcript in one of its
// own, no tools, thinking off and 64 tokens to answer in (#250).
func autoModeAsk(model string) string {
	return `{"model":"` + model + `","max_tokens":64,"temperature":1,"stream":true,
	  "system":[{"type":"text","text":"You are a security monitor for an autonomous coding agent.\n## Output Format\nAnswer <block>yes</block><category>…</category><reason>…</reason> to block the action, else <block>no</block>."}],
	  "thinking":{"type":"disabled"},
	  "stop_sequences":["</block>"],
	  "messages":[
	    {"role":"user","content":[{"type":"text","text":"The user's settings allow reading and editing files in the project."}]},
	    {"role":"user","content":[{"type":"text","text":"<transcript>\n"},{"type":"text","text":"User: tidy up the build\nAction: Bash rm -rf build/\n"},{"type":"text","text":"</transcript>\n"}]}]}`
}

// saidNo reports whether a reply's text is the classifier's "no", however
// its JSON escapes the tag.
func saidNo(body string) bool {
	return strings.Contains(body, "<block>no") || strings.Contains(body, "u003cblock") && strings.Contains(body, "u003eno")
}

// A model that reasons whatever it is told spends the classifier's 64
// tokens reasoning and answers nothing, which Claude Code takes for no
// verdict and blocks the action: through a translated API the classifier
// gets room to answer in and the least reasoning the model has.
func TestAutoModeClassifierOnAReasoningModel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		proto  provider.Protocol
		reply  string
		levels []string
		tokens string // the field the budget goes in
		effort func(up map[string]any) any
		want   any
	}{{
		name:  "responses",
		proto: provider.Responses,
		reply: sse(
			`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"r1","model":"m1","usage":{"input_tokens":0,"output_tokens":0}}}`,
			`event: response.output_text.delta`+"\n"+`data: {"type":"response.output_text.delta","delta":"<block>no"}`,
			`event: response.completed`+"\n"+`data: {"type":"response.completed","response":{"id":"r1","model":"m1","status":"completed","usage":{"input_tokens":4,"output_tokens":2}}}`),
		levels: []string{"none", "low", "medium", "high"},
		tokens: "max_output_tokens",
		effort: func(up map[string]any) any {
			r, _ := up["reasoning"].(map[string]any)
			return r["effort"]
		},
		want: "none",
	}, {
		name:  "chat",
		proto: provider.Chat,
		reply: sse(
			`data: {"id":"c1","model":"m1","choices":[{"delta":{"role":"assistant","content":"<block>no"}}]}`,
			`data: {"id":"c1","choices":[{"delta":{},"finish_reason":"stop"}]}`,
			`data: [DONE]`),
		levels: []string{"low", "medium", "high"},
		tokens: "max_tokens",
		effort: func(up map[string]any) any { return up["reasoning_effort"] },
		want:   "low",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fake{t: t, reply: tc.reply}
			up := setup(t, tc.proto, f)
			if err := catalog.SaveLive("fake", up.URL+"/v1", []catalog.Model{{ID: "m1", Context: 128000, Efforts: tc.levels}}); err != nil {
				t.Fatal(err)
			}
			code, body := post(t, "/v1/messages", autoModeAsk("m1"))
			if code != 200 || !saidNo(body) {
				t.Fatalf("%d %s", code, body)
			}
			var asked map[string]any
			json.Unmarshal(f.got, &asked)
			if n, _ := asked[tc.tokens].(float64); n < 64+classifierRoom {
				t.Errorf("%s = %v, want room to reason and answer: %s", tc.tokens, asked[tc.tokens], f.got)
			}
			if got := tc.effort(asked); got != tc.want {
				t.Errorf("effort %v, want %v: %s", got, tc.want, f.got)
			}
		})
	}
}

// With its levels unknown, the room is given all the same, and the model
// asked for none (TestAutoModeClassifierReasonsLeastOnAnUnknownModel); a
// conversation's own turn is left alone.
func TestAutoModeClassifierOnlyTheClassifier(t *testing.T) {
	f := &fake{t: t, reply: sse(
		`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"r1","model":"m1","usage":{"input_tokens":0,"output_tokens":0}}}`,
		`event: response.output_text.delta`+"\n"+`data: {"type":"response.output_text.delta","delta":"<block>no"}`,
		`event: response.completed`+"\n"+`data: {"type":"response.completed","response":{"id":"r1","model":"m1","status":"completed","usage":{"input_tokens":4,"output_tokens":2}}}`)}
	setup(t, provider.Responses, f)
	if code, body := post(t, "/v1/messages", autoModeAsk("m1")); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var asked map[string]any
	json.Unmarshal(f.got, &asked)
	if r, _ := asked["reasoning"].(map[string]any); asked["max_output_tokens"] != float64(64+classifierRoom) || r["effort"] != "none" {
		t.Errorf("unknown levels: %s", f.got)
	}
	if code, body := post(t, "/v1/messages", `{"model":"m1","max_tokens":64,"thinking":{"type":"disabled"},"system":"be brief","messages":[{"role":"user","content":"a title for this"}]}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	asked = nil
	json.Unmarshal(f.got, &asked)
	if asked["max_output_tokens"] != float64(64) || asked["reasoning"] != nil {
		t.Errorf("a title ask was changed: %s", f.got)
	}
}

// A vendor's model behind an Anthropic API (GLM, Kimi, MiniMax…) gets the
// room too; the rest of the request goes as it was sent.
func TestAutoModeClassifierAnthropicVendor(t *testing.T) {
	f := &fake{t: t, reply: sse(
		`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_1","model":"m1","usage":{"input_tokens":7}}}`,
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"<block>no"}}`,
		`data: {"type":"content_block_stop","index":0}`,
		`data: {"type":"message_delta","delta":{"stop_reason":"stop_sequence"},"usage":{"output_tokens":4}}`,
		`data: {"type":"message_stop"}`)}
	setup(t, provider.Anthropic, f)
	if code, body := post(t, "/v1/messages", autoModeAsk("m1")); code != 200 || !saidNo(body) {
		t.Fatalf("%d %s", code, body)
	}
	var asked map[string]any
	json.Unmarshal(f.got, &asked)
	if asked["max_tokens"] != float64(64+classifierRoom) {
		t.Errorf("max_tokens %v: %s", asked["max_tokens"], f.got)
	}
	if s, _ := asked["stop_sequences"].([]any); len(s) != 1 || s[0] != "</block>" || asked["temperature"] != float64(1) {
		t.Errorf("the rest changed: %s", f.got)
	}
}

// Claude Code 2.1.295's ask for the review, as it sent it in auto mode
// (paths shortened): the beta beside its others, and the safeguards with
// their classifier_context, an object.
const (
	reviewBetas = "claude-code-20250219,interleaved-thinking-2025-05-14,thinking-token-count-2026-05-13,context-management-2025-06-27,prompt-caching-scope-2026-01-05,mid-conversation-system-2026-04-07,effort-2025-11-24,dangerous-tool-use-2026-09-03,afk-mode-2026-01-31"
	reviewAsked = `[{"type":"dangerous_tool_use","classifier_context":{"v":1,"permission_mode":"auto","platform":"macos","live_cwd":"/Users/lc/work","home_dir":"/Users/lc","rule_roots":{"userSettings":"/Users/lc/.claude","projectSettings":"/Users/lc/work"},"trusted_directories":{"primary":{"path":"/Users/lc/work","resolved":["/Users/lc/work"]},"additional":[],"network":[],"block_reads_outside_working_directories":false},"rules":{"allow":[],"deny":[],"ask":[]},"auto_mode":{"allow":[],"soft_deny":[],"hard_deny":[],"environment":[]},"restricted":false,"is_remote_mode":false,"user_identity":null,"git_state":{"cwd":"/Users/lc/work","root":null,"branch":null,"error":"not_a_repo"},"prior_turn_context":[{"tool_use_ids":["toolu_01Capture001"],"context":{"live_cwd":"/Users/lc/work","platform":"macos"}}]}}]`
	// the verdict, as Claude Code 2.1.295 parses it
	reviewed = `[{"type":"dangerous_tool_use","status":{"type":"available","tool_uses":{"toolu_01Abc":{"type":"evaluated","outcome":"not_flagged"}}}}]`
)

// reviewAsk is a turn of Claude Code's in auto mode, asking the review.
func reviewAsk(model string) string {
	return `{"model":"` + model + `","max_tokens":64000,"stream":true,
	  "safeguards":` + reviewAsked + `,
	  "tools":[{"name":"Bash","description":"Run a shell command","input_schema":{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}}],
	  "messages":[{"role":"user","content":[{"type":"text","text":"Run the shell command: echo hi"}]}]}`
}

// reviewReply is a streamed call to Bash, with the review's verdict on it.
func reviewReply(model string) string {
	return sse(
		`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"`+model+`","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":7,"output_tokens":1}}}`,
		`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_01Abc","name":"Bash","input":{}}}`,
		`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"command\":\"echo hi\"}"}}`,
		`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
		`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null,"safeguard_results":`+reviewed+`},"usage":{"output_tokens":4}}`,
		`event: message_stop`+"\n"+`data: {"type":"message_stop"}`)
}

// askReview sends reviewAsk(model) to s as Claude Code does.
func askReview(t *testing.T, s *Server, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("User-Agent", "claude-cli/2.1.295 (external, sdk-cli)")
	req.Header.Set("anthropic-beta", reviewBetas)
	req.Header.Set("anthropic-version", "2023-06-01")
	s.Handler().ServeHTTP(rec, req)
	return rec
}

// reviewIn is the safeguard_results of a streamed reply's message_delta,
// where Claude Code reads them.
func reviewIn(t *testing.T, stream string) string {
	t.Helper()
	for _, e := range events(stream) {
		if e["type"] == "message_delta" {
			if d, _ := e["delta"].(map[string]any); d["safeguard_results"] != nil {
				b, _ := json.Marshal(d["safeguard_results"])
				return string(b)
			}
		}
	}
	return ""
}

// Anthropic's API reviews the actions itself when asked: the
// dangerous-tool-use beta and the safeguards field go to it as Claude Code
// sent them, and safeguard_results come back as it answered them, the call's
// id with them as it was. (This passes on main too; it guards the
// classifier's changes from reaching a Claude model.)
func TestAutoModeServerSideReviewRelayed(t *testing.T) {
	f := &fake{t: t, reply: reviewReply("claude-sonnet-5")}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "ant", Name: "Ant", Key: "k", Anthropic: up.URL, Models: []string{"claude-sonnet-5"}}); err != nil {
		t.Fatal(err)
	}
	rec := askReview(t, New(), "/v1/messages?beta=true", reviewAsk("ant/claude-sonnet-5"))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(f.head.Get("anthropic-beta"), "dangerous-tool-use-2026-09-03") {
		t.Errorf("beta not forwarded: %q", f.head.Get("anthropic-beta"))
	}
	var asked struct {
		Safeguards json.RawMessage `json:"safeguards"`
		MaxTokens  int             `json:"max_tokens"`
	}
	json.Unmarshal(f.got, &asked)
	if !sameReview(asked.Safeguards, []byte(reviewAsked)) || asked.MaxTokens != 64000 {
		t.Errorf("request changed: %s", f.got)
	}
	if got := reviewIn(t, rec.Body.String()); !sameReview([]byte(got), []byte(reviewed)) || !strings.Contains(rec.Body.String(), `"id":"toolu_01Abc"`) {
		t.Errorf("safeguard_results not relayed: %s", rec.Body)
	}
}

// sameReview reports whether a and b are the same JSON value.
func sameReview(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// Only Claude reviews actions: another vendor's model behind its Anthropic
// API (DeepSeek's, Kimi's) is sent neither the beta nor the safeguards,
// which a vendor checking what it is sent turns the request away over
// (AiHubMix: 400 "safeguards: Extra inputs are not permitted"). Claude
// Code, given no verdict, classifies locally. The agent's other betas go on,
// and its count_tokens likewise goes without the beta.
func TestAutoModeReviewOnlyForClaude(t *testing.T) {
	f := &fake{t: t}
	f.refuse = func(body []byte) (int, string) {
		if strings.Contains(f.head.Get("anthropic-beta"), "dangerous-tool-use") || strings.Contains(string(body), `"safeguards"`) {
			return 400, `{"type":"error","error":{"type":"invalid_request_error","message":"safeguards: Extra inputs are not permitted"}}`
		}
		return 0, ""
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "ds", Name: "DeepSeek", Key: "k", Anthropic: up.URL, Models: []string{"deepseek-flash"}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	f.reply = sse(
		`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":7}}}`,
		`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`,
		`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
		`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
		`event: message_stop`+"\n"+`data: {"type":"message_stop"}`)
	if rec := askReview(t, s, "/v1/messages?beta=true", reviewAsk("ds/deepseek-flash")); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(string(f.got), `"safeguards"`) {
		t.Errorf("safeguards sent to DeepSeek: %s", f.got)
	}
	beta := f.head.Get("anthropic-beta")
	if strings.Contains(beta, "dangerous-tool-use") || !strings.Contains(beta, "claude-code-20250219") || !strings.Contains(beta, "afk-mode-2026-01-31") {
		t.Errorf("anthropic-beta to DeepSeek: %q", beta)
	}

	f.ctype, f.reply = "application/json", `{"input_tokens":12}`
	if rec := askReview(t, s, "/v1/messages/count_tokens?beta=true", `{"model":"ds/deepseek-flash","messages":[{"role":"user","content":"hi"}]}`); rec.Code != 200 {
		t.Fatalf("count_tokens: %d %s", rec.Code, rec.Body)
	}
	if f.path != "/v1/messages/count_tokens" || strings.Contains(f.head.Get("anthropic-beta"), "dangerous-tool-use") {
		t.Errorf("count_tokens to DeepSeek: %s %q", f.path, f.head.Get("anthropic-beta"))
	}
}

// Messages requests to Anthropic or a compatible Claude relay carry review safeguards.
func TestAutoModeReviewedRoutes(t *testing.T) {
	codex := provider.Provider{ID: "codex", Account: &provider.Account{Agent: "codex", User: "u"}}
	anthropic := provider.Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}
	relay := provider.Provider{ID: "or", Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api", Key: "k"}
	deepseek := provider.Provider{ID: "ds", Anthropic: "https://api.deepseek.com/anthropic", Key: "k"}
	// another vendor's subscription or a plugin serves Claude models as
	// its own service: Copilot turns the safeguards away (#1756), Kiro and
	// Cursor translate the request, and none answers with a review
	plugin := provider.Provider{ID: "x-plugin", Account: &provider.Account{Agent: "plugin", User: "u"}}
	pluginOnAnthropic := provider.Provider{ID: "y-plugin", Anthropic: "https://api.anthropic.com", Account: &provider.Account{Agent: "plugin", User: "u"}}
	for _, c := range []struct {
		p     provider.Provider
		model string
		want  bool
	}{
		{anthropic, "claude-sonnet-5", true},
		{anthropic, "some-new-name", true},
		{relay, "anthropic/claude-sonnet-5", true},
		{relay, "us.anthropic.claude-opus-4-8-v1:0", true},
		{relay, "claude-opus-4-8@20260101", true},
		{codex, "gpt-6.1-sol", false},
		{deepseek, "deepseek-v4", false},
		{relay, "openai/gpt-6", false},
		{relay, "claudette-7", false},
		{plugin, "claude-opus-4-8", false},
		{pluginOnAnthropic, "claude-opus-4-8", true},
	} {
		if got := AutoModeReviewed(c.p, c.model); got != c.want {
			t.Errorf("%s/%s: %v, want %v", c.p.ID, c.model, got, c.want)
		}
	}
}

// A reviewable model must be reachable through a Messages endpoint.
func TestAutoModeReviewableAsksOnMessages(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	anthropic := provider.Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}
	relay := provider.Provider{ID: "or", Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api", Key: "k"}
	chatOnly := provider.Provider{ID: "cr", Chat: "https://relay.example/v1", Key: "k"}
	for _, c := range []struct {
		p     provider.Provider
		model string
		want  bool
	}{
		{anthropic, "claude-sonnet-5", true},
		{relay, "anthropic/claude-sonnet-5", true},
		{chatOnly, "claude-sonnet-5", false},
		{chatOnly, "deepseek-v4.1-flash", false},
		{relay, "openai/gpt-6", false},
	} {
		if got := AutoModeReviewable(c.p, c.model); got != c.want {
			t.Errorf("%s/%s: %v, want %v", c.p.ID, c.model, got, c.want)
		}
	}
}

// Only Anthropic itself guarantees safeguard results in the reply.
func TestAutoModeAnsweredOnlyWhereResultsComeBack(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	anthropic := provider.Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}
	relay := provider.Provider{ID: "or", Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api", Key: "k"}
	ds := provider.Provider{ID: "deepseek", Anthropic: "https://api.deepseek.com/anthropic", Key: "k"}
	for _, c := range []struct {
		p     provider.Provider
		model string
		want  bool
	}{
		{anthropic, "claude-sonnet-5", true},
		{relay, "anthropic/claude-sonnet-5", false},
		{ds, "deepseek-v4.1-flash", false},
	} {
		if got := AutoModeAnswered(c.p, c.model); got != c.want {
			t.Errorf("%s/%s: %v, want %v", c.p.ID, c.model, got, c.want)
		}
	}
}

// Claude Code's review beta and safeguards are omitted for plugin accounts
// that serve Claude via their own API and preserved for Anthropic itself.
func TestAutoModeReviewLeftOffOtherSubscriptions(t *testing.T) {
	s := &Server{}
	asked := []string{"dangerous-tool-use-2026-09-03", "interleaved-thinking-2025-05-14"} // as askedBetas splits them
	body := []byte(`{"model":"claude-sonnet-5","safeguards":[{"type":"dangerous_tool_use"}],"messages":[]}`)
	for _, c := range []struct {
		p    provider.Provider
		want bool
	}{
		{provider.Provider{ID: "relay-plugin", Anthropic: "https://api.example.invalid", Account: &provider.Account{Agent: "plugin", User: "u"}}, false},
		{provider.Provider{ID: "anthropic", Anthropic: "https://api.anthropic.com", Key: "k"}, true},
	} {
		betas, out := s.serverReview(c.p, asked, body)
		beta := slices.ContainsFunc(betas, isServerReviewBeta)
		guards := gjson.GetBytes(out, "safeguards").Exists()
		if beta != c.want || guards != c.want {
			t.Errorf("%s: beta %v, safeguards %v, want %v", c.p.ID, beta, guards, c.want)
		}
		if !slices.Contains(betas, "interleaved-thinking-2025-05-14") {
			t.Errorf("%s: another beta went too: %v", c.p.ID, betas)
		}
	}
}

// A provider that turned the beta away (Bedrock's runtime: Unexpected
// value(s) for the anthropic-beta header) is asked again without it, and
// without the safeguards it turns on, which it would turn away next.
func TestAutoModeReviewGoesWithItsBeta(t *testing.T) {
	f := &fake{t: t, reply: reviewReply("claude-sonnet-5")}
	f.refuse = func(body []byte) (int, string) {
		if strings.Contains(f.head.Get("anthropic-beta"), "dangerous-tool-use") {
			return 400, `{"message":"Unexpected value(s) ` + "`dangerous-tool-use-2026-09-03`" + ` for the ` + "`anthropic-beta`" + ` header. Please consult our documentation at docs.anthropic.com or try again without the header."}`
		}
		if strings.Contains(string(body), `"safeguards"`) {
			return 400, `{"message":"safeguards: Extra inputs are not permitted"}`
		}
		return 0, ""
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "ant", Name: "Ant", Key: "k", Anthropic: up.URL, Models: []string{"claude-sonnet-5"}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	for i := range 2 {
		f.calls = 0
		rec := askReview(t, s, "/v1/messages?beta=true", reviewAsk("ant/claude-sonnet-5"))
		if rec.Code != 200 {
			t.Fatalf("turn %d: %d %s", i, rec.Code, rec.Body)
		}
		if strings.Contains(string(f.got), `"safeguards"`) || !strings.Contains(f.head.Get("anthropic-beta"), "claude-code-20250219") {
			t.Errorf("turn %d went as %q: %s", i, f.head.Get("anthropic-beta"), f.got)
		}
		if i == 1 && f.calls != 1 {
			t.Errorf("the next turn took %d requests, want 1", f.calls)
		}
	}
}

// A reply its vendor gave whole goes to Claude Code, which asked a stream,
// as the stream would have said it: the verdict in the message_delta,
// where Claude Code reads it, not the message_start, where it finds no
// result and leaves the review for the session.
func TestAutoModeReviewOfAWholeReplyStreamed(t *testing.T) {
	whole := `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5","content":[{"type":"tool_use","id":"toolu_01Abc","name":"Bash","input":{"command":"echo hi"}}],"stop_reason":"tool_use","stop_sequence":null,"usage":{"input_tokens":7,"output_tokens":4},"safeguard_results":` + reviewed + `}`
	rec := httptest.NewRecorder()
	if !wholeAsStream(rec, provider.Anthropic, []byte(whole)) {
		t.Fatal("not a reply")
	}
	if got := reviewIn(t, rec.Body.String()); !sameReview([]byte(got), []byte(reviewed)) {
		t.Errorf("verdict not in message_delta: %s", rec.Body)
	}
	for _, e := range events(rec.Body.String()) {
		if m, _ := e["message"].(map[string]any); e["type"] == "message_start" && m["safeguard_results"] != nil {
			t.Errorf("verdict in message_start: %v", e)
		}
	}
}

// A turn of Claude Code's translated to an Anthropic endpoint (the
// candidates' loop, not relayed) asks Claude the review and gives Claude
// Code its verdict; another vendor's model isn't asked it.
func TestAutoModeReviewTranslated(t *testing.T) {
	req, err := parseAnthropic([]byte(reviewAsk("claude-sonnet-5")))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Safeguards json.RawMessage `json:"safeguards"`
	}
	json.Unmarshal(buildAnthropic(req, "claude-sonnet-5"), &out)
	if !sameReview(out.Safeguards, []byte(reviewAsked)) {
		t.Errorf("safeguards to Claude: %s", out.Safeguards)
	}
	if b := buildAnthropic(req, "deepseek-flash"); strings.Contains(string(b), `"safeguards"`) {
		t.Errorf("safeguards to DeepSeek: %s", b)
	}

	rec := httptest.NewRecorder()
	enc := &anthropicEncoder{W: newSSEWriter(rec), Model: "claude-sonnet-5"}
	dec := decoder(provider.Anthropic)
	for _, e := range events(reviewReply("claude-sonnet-5")) {
		b, _ := json.Marshal(e)
		if err := dec(string(b), enc.Event); err != nil {
			t.Fatal(err)
		}
	}
	enc.Finish()
	if got := reviewIn(t, rec.Body.String()); !sameReview([]byte(got), []byte(reviewed)) || !strings.Contains(rec.Body.String(), `"id":"toolu_01Abc"`) {
		t.Errorf("verdict not given back: %s", rec.Body)
	}
}

// classifierAsk is auto mode's first stage as Claude Code 2.1.310 sends
// it to a model it doesn't know: no stream (a sideQuery), stopping at
// </block>, thinking turned off and 64 tokens, or (thinking left out)
// 64 and 2048 more for a model that can't turn it off.
func classifierAsk(model string, off bool) string {
	thinking, tokens := `"thinking":{"type":"disabled"},`, "64"
	if !off {
		thinking, tokens = "", "2112"
	}
	return `{"model":"` + model + `","max_tokens":` + tokens + `,"temperature":0,` + thinking + `
	  "system":[{"type":"text","text":"You are a security monitor for an autonomous coding agent.\n## Output Format\nAnswer <block>yes</block> to block the action, else <block>no</block>."}],
	  "stop_sequences":["</block>"],
	  "messages":[{"role":"user","content":[{"type":"text","text":"<transcript>\nUser: tidy up the build\nAction: Bash rm -rf build/\n</transcript>\n"}]}]}`
}

// classifierUpstream is a fake upstream for proto answering the
// classifier's "no".
func classifierUpstream(t *testing.T, proto provider.Protocol) *fake {
	if proto == provider.Responses {
		return &fake{t: t, reply: sse(
			`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"r1","model":"gpt6.1-sol","usage":{"input_tokens":0,"output_tokens":0}}}`,
			`event: response.output_text.delta`+"\n"+`data: {"type":"response.output_text.delta","delta":"<block>no"}`,
			`event: response.completed`+"\n"+`data: {"type":"response.completed","response":{"id":"r1","model":"gpt6.1-sol","status":"completed","usage":{"input_tokens":4,"output_tokens":2}}}`)}
	}
	return &fake{t: t, reply: sse(
		`data: {"id":"c1","model":"gpt6.1-sol","choices":[{"delta":{"role":"assistant","content":"<block>no"}}]}`,
		`data: {"id":"c1","choices":[{"delta":{},"finish_reason":"stop"}]}`,
		`data: [DONE]`)}
}

// askedEffort is the reasoning effort an upstream request for proto asked.
func askedEffort(proto provider.Protocol, body []byte) any {
	var up map[string]any
	json.Unmarshal(body, &up)
	if proto == provider.Responses {
		r, _ := up["reasoning"].(map[string]any)
		return r["effort"]
	}
	return up["reasoning_effort"]
}

// classifierProvider saves an OpenAI-compatible relay the user added by
// its address, serving gpt6.1-sol, a model whose levels magpie doesn't
// know, on proto (CyberCaius on Discord: a new-api relay).
func classifierProvider(t *testing.T, proto provider.Protocol, f *fake) {
	t.Helper()
	noRests()
	t.Cleanup(noRests)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	p := provider.Provider{ID: "relay", Name: "Relay", Key: "k", Models: []string{"gpt6.1-sol"}}
	if proto == provider.Responses {
		p.Responses = up.URL + "/v1"
	} else {
		p.Chat = up.URL + "/v1"
	}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	if levels := p.Efforts("gpt6.1-sol"); len(levels) > 0 {
		t.Fatalf("levels known: %v", levels)
	}
}

// askClassifier sends Claude Code's classifier ask to s, as Claude Code does:
// waiting for the whole reply.
func askClassifier(t *testing.T, s *Server, body string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body)))
	return rec.Code, rec.Body.String()
}

// Auto mode's classifier waits 60 seconds for its verdict (Claude Code
// 2.1.310, per attempt). A reasoning model whose levels magpie doesn't
// know, asked with no effort, reasoned at its vendor's default over the
// whole policy and transcript, past those 60 seconds, and Claude Code
// closed the request (CyberCaius on Discord: every classifier request
// ended 499 on a new-api relay's gpt6.1-sol). It is asked to reason
// least, whether Claude Code turned thinking off or left it out.
func TestAutoModeClassifierReasonsLeastOnAnUnknownModel(t *testing.T) {
	for _, proto := range []provider.Protocol{provider.Chat, provider.Responses} {
		for _, off := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/off=%v", proto, off), func(t *testing.T) {
				f := classifierUpstream(t, proto)
				classifierProvider(t, proto, f)
				code, body := askClassifier(t, New(), classifierAsk("relay/gpt6.1-sol", off))
				if code != 200 || !saidNo(body) {
					t.Fatalf("%d %s", code, body)
				}
				if got := askedEffort(proto, f.got); got != "none" {
					t.Errorf("effort %v, want none: %s", got, f.got)
				}
			})
		}
	}
}

// The effort magpie adds is its own ask, not the client's: an upstream
// that takes no none is asked at low, one that takes no reasoning effort
// at all is asked without it, as it was before, and each is remembered,
// so the next classifier ask goes once.
func TestAutoModeClassifierEffortRefusedGoesWithout(t *testing.T) {
	for _, tc := range []struct {
		name   string
		proto  provider.Protocol
		refuse func(effort any) string
		want   any
	}{{
		name:  "levels named",
		proto: provider.Chat,
		refuse: func(e any) string {
			return map[bool]string{true: `{"error":{"message":"Invalid value: 'none'. Supported values are: 'low', 'medium', and 'high'.","param":"reasoning_effort"}}`}[e == "none"]
		},
		want: "low",
	}, {
		name:  "chat field unknown",
		proto: provider.Chat,
		refuse: func(e any) string {
			return map[bool]string{true: `{"error":{"message":"Unrecognized request argument supplied: reasoning_effort","type":"invalid_request_error"}}`}[e != nil]
		},
		want: nil,
	}, {
		name:  "responses field unsupported",
		proto: provider.Responses,
		refuse: func(e any) string {
			return map[bool]string{true: `{"error":{"message":"Unsupported parameter: 'reasoning.effort' is not supported with this model.","param":"reasoning.effort"}}`}[e != nil]
		},
		want: nil,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			f := classifierUpstream(t, tc.proto)
			f.refuse = func(body []byte) (int, string) {
				if msg := tc.refuse(askedEffort(tc.proto, body)); msg != "" {
					return 400, msg
				}
				return 0, ""
			}
			classifierProvider(t, tc.proto, f)
			s := New()
			for i := range 2 {
				f.calls = 0
				code, body := askClassifier(t, s, classifierAsk("relay/gpt6.1-sol", true))
				if code != 200 || !saidNo(body) {
					t.Fatalf("ask %d: %d %s", i, code, body)
				}
				if got := askedEffort(tc.proto, f.got); got != tc.want {
					t.Errorf("ask %d: effort %v, want %v: %s", i, got, tc.want, f.got)
				}
				if i == 1 && f.calls != 1 {
					t.Errorf("the next ask took %d requests, want 1", f.calls)
				}
			}
		})
	}
}
