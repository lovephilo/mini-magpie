package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// museReasoningID is the reasoning item id Muse Spark on OpenCode handed
// Codex, as echo_ts's error quotes it: two ids joined with a colon.
const museReasoningID = "rs_6aca2fc7533c979d5f0e4f7a:rs_01a125caa544754e9a3c70080100b009"

// museConversation is echo_ts's conversation after the switch: a user
// turn, Muse's reasoning at input[1] with its id and its sealed content,
// a call Muse made (its item id joined the same way) and its output, and
// Muse's answer.
const museConversation = `{"type":"message","role":"user","content":[{"type":"input_text","text":"fix the login bug"}]},
  {"type":"reasoning","id":"` + museReasoningID + `","summary":[],"encrypted_content":"muse-sealed"},
  {"type":"function_call","id":"fc_6aca2fc7533c979d5f0e4f7b:fc_01a125caa544754e9a3c70080100b00a","call_id":"call_muse_1","name":"shell","arguments":"{\"cmd\":\"ls\"}"},
  {"type":"function_call_output","call_id":"call_muse_1","output":"main.go"},
  {"type":"message","id":"msg_6aca2fc7533c979d5f0e4f7c:msg_01a125caa544754e9a3c70080100b00b","role":"assistant","content":[{"type":"output_text","text":"I fixed main.go"}]}`

// openaiItemID is the id OpenAI takes on an input item.
var openaiItemID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// idChecker plays OpenAI's /responses as Copilot passes it on: an input
// item whose id has another character is refused with OpenAI's 400, word
// for word as echo_ts got it (Copilot's name is magpie's, before it).
// With check off it takes any id, as OpenCode does its own.
type idChecker struct {
	mu     sync.Mutex
	check  bool
	inputs [][]map[string]any
}

func (u *idChecker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var q struct {
		Input []map[string]any `json:"input"`
	}
	json.Unmarshal(body, &q)
	u.mu.Lock()
	u.inputs = append(u.inputs, q.Input)
	u.mu.Unlock()
	for i, it := range q.Input {
		id, ok := it["id"].(string)
		if !u.check || !ok {
			continue
		}
		if !openaiItemID.MatchString(id) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"Invalid 'input[`+strconv.Itoa(i)+`].id': '`+id+`'. Expected an ID that contains letters, numbers, underscores, or dashes, but this value contained additional characters.","type":"invalid_request_error","param":"input[`+strconv.Itoa(i)+`].id","code":"invalid_value"}}`)
			return
		}
		// and one longer than the 64 an id may have, word for word as
		// isnine got it (#4525), ghjkllasdf-fake's 444 alike (#4527)
		if len(id) > 64 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"Invalid 'input[`+strconv.Itoa(i)+`].id': string too long. Expected a string with maximum length 64, but got a string with length `+strconv.Itoa(len(id))+` instead.","type":"invalid_request_error","param":"input[`+strconv.Itoa(i)+`].id","code":"string_too_long"}}`)
			return
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	io.WriteString(w, sse(
		`data: {"type":"response.created","response":{"id":"resp_1","status":"in_progress"}}`,
		`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":"DONE"}]}}`,
		`data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[],"usage":{"input_tokens":5,"output_tokens":1}}}`))
}

func (u *idChecker) asked() [][]map[string]any {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([][]map[string]any(nil), u.inputs...)
}

// checkSent fails unless input is museConversation as an id checker takes
// it: Muse's reasoning gone, every other item there with an id of
// [A-Za-z0-9_-], and the call still paired with its output.
func checkSent(t *testing.T, input []map[string]any) {
	t.Helper()
	var types []string
	for _, it := range input {
		types = append(types, it["type"].(string))
		if id, ok := it["id"].(string); ok && !openaiItemID.MatchString(id) {
			t.Errorf("item id %q sent", id)
		}
		if it["type"] == "reasoning" {
			t.Errorf("Muse's reasoning sent: %v", it)
		}
	}
	if got := strings.Join(types, ","); !strings.HasPrefix(got, "message,function_call,function_call_output,message") {
		t.Errorf("items sent: %s", got)
	}
	b, _ := json.Marshal(input)
	for _, want := range []string{`"fc_6aca2fc7533c979d5f0e4f7b_fc_01a125caa544754e9a3c70080100b00a"`, `"call_muse_1"`, "I fixed main.go", "fix the login bug"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("input lacks %s: %s", want, b)
		}
	}
}

// A relay in front of OpenAI, which magpie can't tell from any other
// upstream, refuses the ids as OpenAI does: asked once more with ids it
// takes, and from then on asked that way at once.
func TestRelayRefusingItemIDsAskedAgain(t *testing.T) {
	fresh(t)
	up := &idChecker{check: true}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Models: []string{"gpt-6.1"}, Responses: srv.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	s := New()
	for turn := range 2 {
		rec := codexPostTo(s, `{"model":"relay/gpt-6.1","stream":true,"store":false,"input":[`+museConversation+`]}`)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "DONE") {
			t.Fatalf("turn %d: %d %s", turn, rec.Code, rec.Body.String())
		}
	}
	asked := up.asked()
	if len(asked) != 3 {
		t.Fatalf("asked the relay %d times, want 2 for the first turn and 1 for the second", len(asked))
	}
	checkSent(t, asked[1])
	checkSent(t, asked[2])
}

// OpenCode, where Muse made them, gets Muse's items as Codex sent them:
// its reasoning, id and seal, is its own to read back.
func TestMuseKeepsItsOwnItemIDs(t *testing.T) {
	fresh(t)
	up := &idChecker{}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	if err := provider.Save(provider.Provider{ID: "zen", Name: "OpenCode", Key: "k", Models: []string{"muse-spark-1.3-contributor"}, Responses: srv.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	rec := codexPostTo(New(), `{"model":"zen/muse-spark-1.3-contributor","stream":true,"store":false,"input":[`+museConversation+`]}`)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	asked := up.asked()
	if len(asked) != 1 {
		t.Fatalf("asked %d times", len(asked))
	}
	b, _ := json.Marshal(asked[0])
	if !strings.Contains(string(b), `"`+museReasoningID+`"`) || !strings.Contains(string(b), "muse-sealed") {
		t.Errorf("Muse's reasoning not sent as it was: %s", b)
	}
}

// Back on one of Codex's own models, on the ChatGPT backend, which checks
// ids as OpenAI does.
func TestCodexOwnModelTakesAnotherVendorsItemIDs(t *testing.T) {
	setup(t, provider.Chat, &fake{t: t})
	up := &idChecker{check: true}
	chatgpt(t, up.ServeHTTP)
	code, body := codexPost(t, `{"model":"gpt-6-luna","stream":true,"store":false,"input":[`+museConversation+`]}`)
	if code != 200 || !strings.Contains(body, "DONE") {
		t.Fatalf("%d %s", code, body)
	}
	asked := up.asked()
	if len(asked) != 1 {
		t.Fatalf("asked the backend %d times", len(asked))
	}
	checkSent(t, asked[0])
}

// An id of 64 of the characters OpenAI takes goes as it came; one of 65
// goes shorter, as its kind's prefix and the sha256 of the whole of it,
// the same every time and never two ids to one — a plain cut could share
// its first 64, as ids of a vendor can begin alike. Copilot's own
// reasoning, overlong and sealed, keeps its place; another vendor's
// (Muse's, its id joined with a colon) still goes. One cut stays cut.
func TestPlainItemIDsBoundItemIDs(t *testing.T) {
	at64 := "msg_" + strings.Repeat("a", 60)
	body := []byte(`{"model":"copilot/gpt-6.1","store":false,"input":[
	  {"type":"message","role":"user","id":"` + at64 + `","content":[{"type":"input_text","text":"hi"}]}]}`)
	if got := plainItemIDs(body); !bytes.Equal(got, body) {
		t.Fatalf("an id of 64 characters was changed: %s", got)
	}

	long := "msg_" + strings.Repeat("A", 440)
	like := "msg_" + strings.Repeat("A", 435) + "1111"
	other := "msg_" + strings.Repeat("A", 435) + "2222"
	rs := "rs_" + strings.Repeat("b", 417)
	body = []byte(`{"model":"copilot/gpt-6.1","store":false,"input":[
	  {"type":"message","role":"user","id":"msg_keep","content":[{"type":"input_text","text":"hi"}]},
	  {"type":"message","role":"assistant","id":"` + long + `","status":"completed","content":[{"type":"output_text","text":"OK"}]},
	  {"type":"reasoning","id":"` + rs + `","summary":[],"encrypted_content":"gAAAA"},
	  {"type":"reasoning","id":"` + museReasoningID + `","summary":[],"encrypted_content":"muse-sealed"},
	  {"type":"web_search_call","id":"` + like + `","status":"completed","action":{"type":"search","query":"a"}},
	  {"type":"web_search_call","id":"` + other + `","status":"completed","action":{"type":"search","query":"b"}}]}`)
	got := plainItemIDs(body)
	var q struct {
		Input []map[string]any `json:"input"`
	}
	if json.Unmarshal(got, &q) != nil {
		t.Fatalf("not a request any more: %s", got)
	}
	var types []string
	var bound string
	for i, it := range q.Input {
		typ, _ := it["type"].(string)
		types = append(types, typ)
		id, _ := it["id"].(string)
		if id == "" {
			continue
		}
		if len(id) > 64 || !openaiItemID.MatchString(id) {
			t.Errorf("id %q sent as an upstream that checks ids takes them", id)
		}
		if i == 1 {
			bound = id
		}
	}
	if got := strings.Join(types, ","); got != "message,message,reasoning,web_search_call,web_search_call" {
		t.Fatalf("items: %s", got)
	}
	if q.Input[0]["id"] != "msg_keep" {
		t.Errorf("an id that fits was changed: %q", q.Input[0]["id"])
	}
	// a message may go without its id, and goes so when it was too long
	if _, ok := q.Input[1]["id"]; ok {
		t.Errorf("the message's overlong id sent: %q", bound)
	}
	boundRS, _ := q.Input[2]["id"].(string)
	if boundRS == "" || !strings.HasPrefix(boundRS, "rs_") {
		t.Errorf("Copilot's own reasoning not sent under its kind's prefix: %q", boundRS)
	}
	if boundRS == rs {
		t.Errorf("the reasoning's id sent as it came: %q", boundRS)
	}
	// Copilot's seal kept (the item is its own to read back)
	if !bytes.Contains(got, []byte("gAAAA")) {
		t.Error("Copilot's reasoning sent without its seal")
	}
	// two ids that begin alike go to two (a plain cut of 64 would share
	// its first 440, so these two would land on one)
	var callIDs []string
	for _, it := range q.Input {
		if it["type"] == "web_search_call" {
			id, _ := it["id"].(string)
			if !strings.HasPrefix(id, "ws_") {
				t.Errorf("a web search call's id not bound under its kind's prefix: %q", id)
			}
			callIDs = append(callIDs, id)
		}
	}
	if len(callIDs) != 2 || callIDs[0] == callIDs[1] {
		t.Errorf("two ids that begin alike went to one: %v", callIDs)
	}
	got = plainItemIDs(got)
	var q2 struct {
		Input []map[string]any `json:"input"`
	}
	if json.Unmarshal(got, &q2) != nil {
		t.Fatalf("not a request any more: %s", got)
	}
	for i, it := range q2.Input {
		id, _ := it["id"].(string)
		want, _ := q.Input[i]["id"].(string)
		if id != want {
			t.Errorf("a cut id was cut again: %q then %q", want, id)
		}
	}
}

// An overlong id of a kind that can't go without one (OpenAI's schema has
// it required) is bound under the
// prefix OpenAI gives that kind, else under its own; one of a kind that may
// go without its id goes without it, its call_id kept; and another vendor's
// reasoning of other characters still goes.
func TestPlainItemIDsBindsOtherKinds(t *testing.T) {
	long := strings.Repeat("Z", 300)
	body := []byte(`{"model":"gpt-6.1","store":false,"input":[
	  {"type":"reasoning","id":"` + long + `","summary":[],"encrypted_content":"gAAAA"},
	  {"type":"reasoning","id":"` + museReasoningID + `","summary":[],"encrypted_content":"muse-sealed"},
	  {"type":"web_search_call","id":"` + long + `","status":"completed","action":{"type":"search","query":"q"}},
	  {"type":"file_search_call","id":"` + long + `","status":"completed","queries":["q"]},
	  {"type":"computer_call","id":"` + long + `","call_id":"cu_call","action":{"type":"screenshot"},"pending_safety_checks":[],"status":"completed"},
	  {"type":"image_generation_call","id":"` + long + `","status":"completed","result":"iVBOR"},
	  {"type":"code_interpreter_call","id":"` + long + `","status":"completed","code":"1","container_id":"cntr_1","outputs":[]},
	  {"type":"mcp_list_tools","id":"` + long + `","server_label":"s","tools":[]},
	  {"type":"mcp_approval_request","id":"` + long + `","server_label":"s","name":"n","arguments":"{}"},
	  {"type":"mcp_call","id":"` + long + `","server_label":"s","name":"n","arguments":"{}"},
	  {"type":"item_kind_x","id":"xk_` + long + `"},
	  {"type":"item_kind_y","id":"` + long + `"},
	  {"type":"tool_search_call","id":"` + long + `","call_id":"ts_1","execution":"client","arguments":{}},
	  {"type":"tool_search_output","id":"` + long + `","call_id":"ts_1","execution":"client","tools":[]},
	  {"type":"custom_tool_call","id":"fc_` + long + `","call_id":"cc_1","name":"apply_patch","input":"x"},
	  {"type":"custom_tool_call_output","id":"` + long + `","call_id":"cc_1","output":"ok"},
	  {"type":"function_call_output","id":"` + long + `","call_id":"fn_1","output":"ok"},
	  {"type":"computer_call_output","id":"` + long + `","call_id":"cu_call","output":{"type":"computer_screenshot","image_url":"data:,"}},
	  {"type":"shell_call","id":"` + long + `","call_id":"sh_1","action":{"commands":["ls"]}},
	  {"type":"shell_call_output","id":"` + long + `","call_id":"sh_1","output":[]},
	  {"type":"apply_patch_call","id":"` + long + `","call_id":"ap_1","status":"completed","operation":{"type":"delete_file","path":"x"}},
	  {"type":"apply_patch_call_output","id":"` + long + `","call_id":"ap_1","status":"completed"},
	  {"type":"mcp_approval_response","id":"` + long + `","approval_request_id":"mcpr_1","approve":true},
	  {"type":"compaction","id":"` + long + `","encrypted_content":"gAAAB"}]}`)
	var q struct {
		Input []map[string]any `json:"input"`
	}
	if err := json.Unmarshal(plainItemIDs(body), &q); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range q.Input {
		typ := it["type"].(string)
		id, has := it["id"].(string)
		if !has {
			ids = append(ids, typ+" without")
			if it["call_id"] == nil && strings.Contains(typ, "_call") {
				t.Errorf("%s sent without its call_id: %v", typ, it)
			}
			continue
		}
		if len(id) != 64 || !openaiItemID.MatchString(id) {
			t.Errorf("id %q not bound to 64 of the characters OpenAI takes", id)
		}
		prefix := ""
		if i := strings.IndexByte(id, '_'); i >= 0 {
			prefix = id[:i+1]
		}
		ids = append(ids, typ+"="+prefix)
	}
	got := strings.Join(ids, ",")
	want := "reasoning=rs_,web_search_call=ws_,file_search_call=fs_,computer_call=cu_," +
		"image_generation_call=ig_,code_interpreter_call=ci_,mcp_list_tools=mcpl_," +
		"mcp_approval_request=mcpr_,mcp_call=mcp_,item_kind_x=xk_,item_kind_y=," +
		"tool_search_call without,tool_search_output without,custom_tool_call without," +
		"custom_tool_call_output without,function_call_output without,computer_call_output without," +
		"shell_call without,shell_call_output without,apply_patch_call without," +
		"apply_patch_call_output without,mcp_approval_response without,compaction without"
	if got != want {
		t.Errorf("ids\n got %s\nwant %s", got, want)
	}
}
