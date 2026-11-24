package protocol

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/gateway/stream"
	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
)

// RefusedStatus is the HTTP status returned for a vendor safety-filter
// refusal so clients and fallback logic treat it as a request refusal rather
// than an upstream outage (#248).
const RefusedStatus = http.StatusBadRequest

// EmptyReply is the error message when a reply ends with no content.
const EmptyReply = "an empty reply (the model answered nothing; try again)"

// ReloopedError is a try's error once its reasoning was found stuck in a
// loop before it said anything, and it was let go for the request to ask
// again (#2436).
const ReloopedError = "the model's reasoning was stuck in a loop before it said anything; asked again"

// HighRiskRefusal is an error's whole message that is a refusal with no
// code beside it (#2400).
const HighRiskRefusal = "The request was rejected because it was considered high risk"

// FilterReasons maps vendor safety-filter stop/error reasons to normalized
// refusal labels.
var FilterReasons = map[string]string{
	"refusal":                  "refusal",
	"content_filter":           "content_filter",
	"content_policy_violation": "content_filter",
	"content_policy_rejected":  "content_policy_rejected",
	"censorship_blocked":       "censorship_blocked",
	"sensitive":                "sensitive",
	"data_inspection_failed":   "data_inspection_failed",
	"DataInspectionFailed":     "data_inspection_failed",
	"SAFETY":                   "safety",
	"PROHIBITED_CONTENT":       "safety",
	"BLOCKLIST":                "safety",
	"SPII":                     "safety",
	"IMAGE_SAFETY":             "safety",
}

// policyCode is an error code that names the vendor's usage policy:
// OpenAI's bio_policy, cyber_policy and the like (#248).
var policyCode = lazyre.New(`^[a-z]+_policy$`)

// sensitiveCode is how Volcengine Ark's errors say its filter refused the
// input or the reply.
var sensitiveCode = lazyre.New(`SensitiveContentDetected$`)

// flaggedWords are how OpenAI's invalid_prompt says the prompt was held to
// its usage policy, rather than malformed.
var flaggedWords = lazyre.New(`(?i)flagged|usage polic`)

// httpSaid is a status an error's words name as one, "(HTTP 503)" or
// "（HTTP 503）".
var httpSaid = lazyre.New(`[(（]\s*HTTP\s*(429|5\d\d)\s*[)）]`)

// TooLongRe matches vendor errors saying the prompt/context exceeded the
// model's context window.
var TooLongRe = lazyre.New(`(?i)context_length_exceeded|prompt is too long|input is too long|(exceeds?|exceeded|over|beyond)( the)?( model'?s?)?( maximum)? context|context (length|limit|window) (exceeded|is exceeded)|context (window )?(is )?full\b|maximum context length|too many (input |prompt )?tokens|上下文(长度)?(超|过长)|超(过|出)(了)?(模型)?(的)?(最大)?上下文` +
	`|input token count.*exceeds the maximum|maximum prompt length is \d|reduce the length of the messages|maximum allowed input length|longer than the model'?s? context length|available context size|greater than the context length|prompt token count of [\d,]+ exceeds the limit|context window exceeds limit|exceeded model token limit|configured context size|prompt too long|prompt exceeds max length|context_window_exceeded|exceeded (max |maximum )?context length|range of input length should be|token limit exceeded|input tokens? (count )?(exceeds?|exceeded) (the )?(max(imum)? )?limit` +
	`|(内容|输入|文本|提示词?|prompt|问题|对话|消息)(内容|文本)?(长度)?\s*(太长|过长|超长)|字数(太多|过多)` +
	`|(内容|输入|文本|提示词?|prompt|问题|对话|消息)[^，。,.;；!！]{0,12}超(过|出)[^，。,.;；!！]{0,12}(长度|token|令牌|字数)` +
	`|(输入|提示词?|prompt)\s*的?\s*(长度|token|令牌|字数)[^，。,.;；!！]{0,8}超(过|出)`)

// PaceWords matches rate-limit / quota pacing errors (distinct from single
// prompt context-length overflows, #4420).
var PaceWords = lazyre.New(`(?i)rate.?limit|per (minute|hour|day)|\bTP[MD]\b|please wait|try again later|throttl|速率|频繁|频率|限流|并发|每(秒|分钟|小时|天|日)|稍后(再试|重试)`)

// RefusedNote formats a normalized vendor safety-filter refusal note.
func RefusedNote(reason string) string {
	return "safety filter: " + reason
}

// ErrorCode returns an error object's string code, or its type when it has none.
func ErrorCode(raw json.RawMessage) string {
	var e struct {
		Code any    `json:"code"`
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return ""
	}
	if c, ok := e.Code.(string); ok && c != "" {
		return c
	}
	return e.Type
}

// PolicyRefusal reports whether raw — an error object, a body holding one,
// or a stream's error event — is a vendor safety-filter refusal.
func PolicyRefusal(raw []byte) (string, bool) {
	var e struct {
		Code    any    `json:"code"`
		Type    string `json:"type"`
		Message string `json:"message"`
		Error   *struct {
			Code    any    `json:"code"`
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return "", false
	}
	code, typ, msg := e.Code, e.Type, e.Message
	if e.Error != nil {
		code, typ, msg = e.Error.Code, e.Error.Type, e.Error.Message
	}
	c, _ := code.(string)
	if c == "" {
		c = typ
	}
	note := func(reason string) (string, bool) {
		if msg = strings.TrimSpace(msg); msg != "" {
			if len(msg) > 1000 {
				msg = msg[:1000] + "…"
			}
			return RefusedNote(reason) + " — " + msg, true
		}
		return RefusedNote(reason), true
	}
	switch r, ok := FilterReasons[c]; {
	case ok:
		return note(r)
	case policyCode.MatchString(c), sensitiveCode.MatchString(c):
		return note(c)
	case c == "1301" && strings.Contains(msg, "敏感"):
		// Zhipu's: "系统检测到输入或生成内容可能包含不安全或敏感内容"
		return note("sensitive")
	case c == "invalid_prompt" && flaggedWords.MatchString(msg):
		return note(c)
	case strings.TrimSpace(msg) == HighRiskRefusal:
		return note("high risk")
	}
	return "", false
}

// FilterRefused returns the refusal code, HTTP status, and synthesized error
// body when a stream error event is a vendor safety-filter refusal (#3274).
func FilterRefused(data string) (string, int, json.RawMessage) {
	code := RefusedCode(data)
	if code == "" {
		return "", 0, nil
	}
	said := code
	c, _ := json.Marshal(map[string]string{"code": code})
	if _, ok := PolicyRefusal(c); !ok {
		said = "content_filter"
	}
	b, _ := json.Marshal(map[string]any{"error": map[string]string{"type": "invalid_request_error", "code": said}})
	return code, RefusedStatus, b
}

// RefusedCode returns the safety-filter refusal code carried by a stream
// error event, or "" if it is not a refusal (#248).
func RefusedCode(data string) string {
	var v struct {
		Error    json.RawMessage `json:"error"`
		Response struct {
			Error json.RawMessage `json:"error"`
		} `json:"response"`
	}
	if json.Unmarshal([]byte(data), &v) != nil {
		return ""
	}
	for _, raw := range []json.RawMessage{v.Response.Error, v.Error, json.RawMessage(data)} {
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		if _, ok := PolicyRefusal(raw); ok {
			if c := ErrorCode(raw); c != "" && c != "error" {
				return c
			}
			return "content_filter"
		}
	}
	return ""
}

// TooLong reports whether a vendor error indicates the prompt exceeds the
// model's context window (excluding max_tokens and rate-limit messages).
func TooLong(status int, msg string) bool {
	if status < 400 || status >= 500 || status == http.StatusTooManyRequests {
		return false
	}
	m := strings.ToLower(msg)
	if strings.Contains(m, "max_tokens") || strings.Contains(m, "max_output_tokens") || strings.Contains(m, "max_completion_tokens") {
		return false
	}
	if PaceWords.MatchString(msg) {
		return false
	}
	return TooLongRe.MatchString(msg)
}

// MagpieSaid reports whether msg is a gateway-generated error (loop guard,
// empty reply, or relooped reasoning) rather than an upstream failure (#4855).
func MagpieSaid(msg string) bool {
	return strings.Contains(msg, stream.LoopGuardSaid) || strings.Contains(msg, EmptyReply) || strings.Contains(msg, ReloopedError)
}

// TextStatus extracts a 429 or 5xx HTTP status explicitly named in an error
// message (e.g. "(HTTP 503)"), returning 0 when none applies.
func TextStatus(msg string) int {
	if MagpieSaid(msg) || TooLong(http.StatusBadRequest, msg) {
		return 0
	}
	m := httpSaid.FindStringSubmatch(msg)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// NamedStatusOf extracts the HTTP 400-599 status an error JSON object names
// for itself (#4855), or falls back to TextStatus on its message.
func NamedStatusOf(errRaw []byte) int {
	if !wirejson.Carries(errRaw) {
		return 0
	}
	var e struct {
		Code    json.RawMessage `json:"code"`
		Status  json.RawMessage `json:"status"`
		Message json.RawMessage `json:"message"`
	}
	var msg string
	if json.Unmarshal(errRaw, &msg) != nil {
		if json.Unmarshal(errRaw, &e) != nil {
			return 0
		}
		json.Unmarshal(e.Message, &msg)
	}
	if MagpieSaid(msg) || TooLong(http.StatusBadRequest, msg) {
		return 0
	}
	num := func(raw json.RawMessage) int {
		var n json.Number
		if len(raw) == 0 || raw[0] < '0' || raw[0] > '9' || json.Unmarshal(raw, &n) != nil {
			return 0
		}
		if i, err := n.Int64(); err == nil && i >= 400 && i < 600 {
			return int(i)
		}
		return 0
	}
	for _, raw := range []json.RawMessage{e.Status, e.Code} {
		if n := num(raw); n != 0 {
			return n
		}
	}
	return TextStatus(msg)
}

// NamedStatus extracts the status an error carried under HTTP 200 names for
// itself (#4855): its error object's own (NamedStatusOf), or TextStatus for
// plain words.
func NamedStatus(body []byte) int {
	var v struct {
		Error json.RawMessage `json:"error"`
	}
	if b := bytes.TrimSpace(body); len(b) > 0 && b[0] == '{' {
		if json.Unmarshal(b, &v) == nil && wirejson.Carries(v.Error) {
			return NamedStatusOf(v.Error)
		}
		return 0
	}
	return TextStatus(string(body))
}
