package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// geminiStreamCRLF frames captured streamGenerateContent chunks with CRLF.
func geminiStreamCRLF(chunks ...string) string {
	var b strings.Builder
	for _, c := range chunks {
		b.WriteString("data: " + c + "\r\n\r\n")
	}
	return b.String()
}

// geminiCallSignature is the thought signature gemini-3.8-flash gave the first
// of geminiSignedCalls' two calls.
const geminiCallSignature = "AY89a19eCdKurFEZ2PceOgYiyMwbMm8TLwl8DZzdn3Ie0nS/ZbkvknSZpfyQAGrkATnFm+UEFu0E3u1mq2ibcTRDR+OeTI1lJHgtGpX6GDlhcIixdZ20"

// geminiSignedCalls is gemini-3.8-flash's captured reply (2026-10-06) to
// "Weather in Paris and in Tokyo? Call the tool for both cities at once.":
// two calls made at once, the first one signed and the second not.
var geminiSignedCalls = geminiStreamCRLF(
	`{"candidates": [{"content": {"role": "model","parts": [{"functionCall": {"name": "get_weather","args": {"city": "Paris"},"id": "call_463646"},"thoughtSignature": "`+geminiCallSignature+`"}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:17.651275Z","responseId": "pUrFaovgJ-iV4_UP_reImQI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"functionCall": {"name": "get_weather","args": {"city": "Tokyo"},"id": "call_463649"}}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:17.651275Z","responseId": "pUrFaovgJ-iV4_UP_reImQI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": ""}]},"finishReason": "STOP"}],"usageMetadata": {"promptTokenCount": 38,"candidatesTokenCount": 32,"totalTokenCount": 70,"trafficType": "ON_DEMAND","promptTokensDetails": [{"modality": "TEXT","tokenCount": 38}],"candidatesTokensDetails": [{"modality": "TEXT","tokenCount": 32}]},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:17.651275Z","responseId": "pUrFaovgJ-iV4_UP_reImQI"}`,
)

// geminiThinkingStream is Gemini's reply to "Is 391 prime? Answer in one short
// sentence." at medium, with thoughts asked for: the summary of its
// thinking a part of its own, then the answer, then a signature on an
// empty part (cut short here).
var geminiThinkingStream = geminiStreamCRLF(
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "**Testing Divisibility**\n\nI'm currently evaluating the primality of 391. My process involves checking for divisibility by prime numbers up to its square root, which is approximately 19.77. I've begun testing with primes 2, 3, 5, 7, 11, 13, 17, and 19.\n\n","thought": true}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "No, 391 is not prime because it is"}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": " divisible by 17 and 23 ($17 \\times 23 = 391$)."}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "","thoughtSignature": "AY89a18F86qTRNOglIpYqN/kZnCtY22JzpO9qF7Q27EsQ3bPInT9r2XEy8I6A9+V"}]},"finishReason": "STOP"}],"usageMetadata": {"promptTokenCount": 13,"candidatesTokenCount": 35,"totalTokenCount": 518,"trafficType": "ON_DEMAND","promptTokensDetails": [{"modality": "TEXT","tokenCount": 13}],"candidatesTokensDetails": [{"modality": "TEXT","tokenCount": 35}],"thoughtsTokenCount": 470},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
)

// geminiPongStream is Gemini's reply to "Reply with exactly: pong".
var geminiPongStream = geminiStreamCRLF(
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "pong"}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:24:49.613681Z","responseId": "AUvFarG6Ja6Z4_UP_LrtmQ8"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "","thoughtSignature": "AY89a19YHSyyko7R+JBFg2gQERtPZVqEh2b7wGoISK4KuSyD7e/9GTg2CbOhNOI+"}]},"finishReason": "STOP"}],"usageMetadata": {"promptTokenCount": 5,"candidatesTokenCount": 1,"totalTokenCount": 6,"trafficType": "ON_DEMAND","promptTokensDetails": [{"modality": "TEXT","tokenCount": 5}],"candidatesTokensDetails": [{"modality": "TEXT","tokenCount": 1}]},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:24:49.613681Z","responseId": "AUvFarG6Ja6Z4_UP_LrtmQ8"}`,
)

// A translated reply from a Gemini upstream (a custom provider's Gemini
// URL, Vertex AI) whose stream stops before a candidate's finishReason is
// a reply cut short, as an Anthropic one with no message_stop or a
// Responses one with no response.completed is (#1562, #1563): the client
// is told so, not handed the part it got as finished (#1643, ggbdpq).
// Vertex AI sends usageMetadata on every chunk, so the cut here is of its
// own reply (geminiThinkingStream), not a sample without it.

// geminiCutStream is geminiThinkingStream stopped a few words into its answer: its
// thought and "No, 391 is not prime because it is", without the rest and
// the last chunk, the one carrying the finishReason.
var geminiCutStream = geminiThinkingStream[:strings.Index(geminiThinkingStream, `data: {"candidates": [{"content": {"role": "model","parts": [{"text": " divisible`)]

// askCutGemini serves path's request body from a custom provider's Gemini URL
// answering with reply as it is.
func askCutGemini(t *testing.T, reply, path, body string) (int, string) {
	t.Helper()
	fresh(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, reply)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "up", Name: "UP", Key: "k", Models: []string{"gemini-3.8-flash"}, Gemini: up.URL + "/v1beta"}); err != nil {
		t.Fatal(err)
	}
	return post(t, path, body)
}

const (
	geminiChatStream = `{"model":"up/gemini-3.8-flash","stream":true,"messages":[{"role":"user","content":"Is 391 prime?"}]}`
	geminiChatWhole  = `{"model":"up/gemini-3.8-flash","messages":[{"role":"user","content":"Is 391 prime?"}]}`
	geminiMessages   = `{"model":"up/gemini-3.8-flash","stream":true,"max_tokens":256,"messages":[{"role":"user","content":"Is 391 prime?"}]}`
)

func TestGeminiUpstreamEndedShort(t *testing.T) {
	if !strings.Contains(geminiCutStream, "not prime because it is") || strings.Contains(geminiCutStream, "divisible") || strings.Contains(geminiCutStream, "finishReason") {
		t.Fatalf("geminiCutStream is not the reply cut: %s", geminiCutStream)
	}
	code, body := askCutGemini(t, geminiCutStream, "/v1/chat/completions", geminiChatStream)
	if code != 200 || !strings.Contains(body, "ended before it was complete") || chatFinish(body) == "stop" {
		t.Errorf("Chat: a cut reply finished as whole (%d): %s", code, body)
	}
	code, body = askCutGemini(t, geminiCutStream, "/v1/messages", geminiMessages)
	if code != 200 || !strings.Contains(body, "ended before it was complete") || strings.Contains(body, "end_turn") {
		t.Errorf("Anthropic: a cut reply finished as whole (%d): %s", code, body)
	}

	// the whole reply, its finishReason on the last chunk, goes as it came
	code, body = askCutGemini(t, geminiThinkingStream, "/v1/chat/completions", geminiChatStream)
	if code != 200 || chatFinish(body) != "stop" || strings.Contains(body, "ended before") {
		t.Errorf("whole: %d %s", code, body)
	}
}

// A client that asked for no stream is told the same 502, rather than
// handed the cut as its whole reply.
func TestGeminiNonStreamEndedShort(t *testing.T) {
	code, body := askCutGemini(t, geminiCutStream, "/v1/chat/completions", geminiChatWhole)
	if code != 502 || !strings.Contains(body, "ended before it was complete") {
		t.Errorf("a cut reply served whole (%d): %s", code, body)
	}
	code, body = askCutGemini(t, geminiThinkingStream, "/v1/chat/completions", geminiChatWhole)
	if code != 200 || !strings.Contains(body, "divisible by 17 and 23") || strings.Contains(body, "ended before") {
		t.Errorf("whole: %d %s", code, body)
	}
}

func TestGeminiEnds(t *testing.T) {
	for chunk, want := range map[string]bool{
		// Vertex AI's usage on every chunk is no end
		`{"candidates": [{"content": {"role": "model","parts": [{"text": "No, 391"}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"}}`: false,
		`{"candidates":[{"content":{"role":"model","parts":[{"text":"hi"}]}}]}`:                                                         false,
		`{"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"STOP"}]}`:                                                true,
		`{"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"MAX_TOKENS"}],"usageMetadata":{"totalTokenCount":5}}`:    true,
		// Code Assist wraps its chunk in a response
		`{"response":{"candidates":[{"content":{"role":"model","parts":[{"text":"Reading."}]}}],"usageMetadata":{"promptTokenCount":100}}}`: false,
		`{"response":{"candidates":[{"content":{"role":"model","parts":[]},"finishReason":"STOP"}]},"traceId":"t"}`:                         true,
		// no candidate at all: the reply said nothing, the empty reply's (#667)
		`{"usageMetadata":{"promptTokenCount":0}}`:                true,
		`{"promptFeedback":{"blockReason":"PROHIBITED_CONTENT"}}`: true,
		`{"response":{"usageMetadata":{"promptTokenCount":0}}}`:   true,
		`not json`: false,
	} {
		if got := geminiEnds([]byte(chunk)); got != want {
			t.Errorf("geminiEnds(%s) = %v, want %v", chunk, got, want)
		}
	}
}
