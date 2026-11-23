package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The usage bodies from the two APIs for the same prompt (#1578).
const (
	responsesCacheUsage   = `{"input_tokens": 12396, "input_tokens_details": {"cached_tokens": 12288}, "output_tokens": 32, "total_tokens": 12428}`
	chatUsageWithoutCache = `{"prompt_tokens": 12364, "completion_tokens": 293, "total_tokens": 12657}`
)

// fakeChatAndResponses answers both APIs with the recorded usage, streamed
// when asked, and records each request's path.
func fakeChatAndResponses(t *testing.T, chatUsage string) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		stream := streamOf(b)
		switch {
		case r.URL.Path == "/v1/responses" && stream:
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"i\",\"output_index\":0,\"content_index\":0,\"delta\":\"ok\"}\n\n"+
				"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"r\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"x\",\"output\":[{\"type\":\"message\",\"id\":\"i\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\"}]}],\"usage\":"+responsesCacheUsage+"}}\n\n")
		case r.URL.Path == "/v1/responses":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"r","object":"response","status":"completed","model":"x","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":`+responsesCacheUsage+`}`)
		case r.URL.Path == "/v1/chat/completions" && stream:
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: {\"id\":\"c\",\"object\":\"chat.completion.chunk\",\"model\":\"x\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"ok\"}}]}\n\n"+
				"data: {\"id\":\"c\",\"object\":\"chat.completion.chunk\",\"model\":\"x\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":"+chatUsage+"}\n\ndata: [DONE]\n\n")
		case r.URL.Path == "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"c","object":"chat.completion","model":"x","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":`+chatUsage+`}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		p := paths
		paths = nil
		return p
	}
}

// messagesUsage is the usage a Messages reply gave the client, whole or
// streamed: the last value of each field the stream named.
func messagesUsage(t *testing.T, reply string) map[string]int {
	t.Helper()
	out := map[string]int{}
	take := func(u map[string]any) {
		for k, v := range u {
			if n, ok := v.(float64); ok {
				out[k] = int(n)
			}
		}
	}
	var whole struct {
		Usage map[string]any `json:"usage"`
	}
	if json.Unmarshal([]byte(reply), &whole) == nil && whole.Usage != nil {
		take(whole.Usage)
		return out
	}
	for _, line := range strings.Split(reply, "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Usage   map[string]any `json:"usage"`
			Message struct {
				Usage map[string]any `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		take(ev.Message.Usage)
		take(ev.Usage)
	}
	return out
}

// Messages replies carry cached input from the model's configured
// Responses API in both streaming and whole replies (#1578).
func TestResponsesCacheUsageReachesMessages(t *testing.T) {
	srv, seen := fakeChatAndResponses(t, chatUsageWithoutCache)
	for _, stream := range []string{"true", "false"} {
		fresh(t)
		if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k",
			Chat: srv.URL + "/v1", Responses: srv.URL + "/v1", Models: []string{"response-model"}}); err != nil {
			t.Fatal(err)
		}
		if err := provider.SetModelAPI("relay/response-model", string(provider.Responses)); err != nil {
			t.Fatal(err)
		}
		seen()
		code, reply := post(t, "/v1/messages", `{"model":"relay/response-model","max_tokens":100,"stream":`+stream+
			`,"system":[{"type":"text","text":"you are","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":"hi"}]}`)
		if code != 200 {
			t.Fatalf("%d %s", code, reply)
		}
		if paths := seen(); len(paths) != 1 || paths[0] != "/v1/responses" {
			t.Fatalf("stream=%s: Messages went to %v, want /v1/responses", stream, paths)
		}
		if u := messagesUsage(t, reply); u["cache_read_input_tokens"] != 12288 || u["input_tokens"] != 108 || u["output_tokens"] != 32 {
			t.Errorf("stream=%s: usage %v, want 12288 read from cache, 108 input, 32 output\n%s", stream, u, reply)
		}
	}
}

// A translated request uses Chat by default. The Chat API's cached token
// count reaches a Messages client as cache_read_input_tokens.
func TestChatAndResponsesKeepChat(t *testing.T) {
	srv, seen := fakeChatAndResponses(t, `{"prompt_tokens": 12364, "completion_tokens": 293, "total_tokens": 12657, "prompt_tokens_details": {"cached_tokens": 12288}}`)
	for _, stream := range []string{"true", "false"} {
		fresh(t)
		if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k",
			Chat: srv.URL + "/v1", Responses: srv.URL + "/v1", Models: []string{"glm-5"}}); err != nil {
			t.Fatal(err)
		}
		seen()
		code, reply := post(t, "/v1/messages", `{"model":"relay/glm-5","max_tokens":100,"stream":`+stream+`,"messages":[{"role":"user","content":"hi"}]}`)
		if code != 200 {
			t.Fatalf("%d %s", code, reply)
		}
		if paths := seen(); len(paths) != 1 || paths[0] != "/v1/chat/completions" {
			t.Fatalf("stream=%s: went to %v, want Chat", stream, paths)
		}
		if u := messagesUsage(t, reply); u["cache_read_input_tokens"] != 12288 || u["input_tokens"] != 76 {
			t.Errorf("stream=%s: usage %v, want 12288 read from cache, 76 input", stream, u)
		}
	}
}
