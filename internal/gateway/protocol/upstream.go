package protocol

import (
	"cmp"
	"encoding/json"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// UpstreamOf is the provider an aggregator's reply (a JSON body, or one
// event of its stream) says answered behind it, "" when it says none.
// An aggregator can report a provider at the top level, inside a
// Messages message, or inside a Responses response.
func UpstreamOf(b []byte) string {
	if !wirejson.BodyHas(b, `"provider"`) {
		return ""
	}
	var v struct {
		Provider json.RawMessage `json:"provider"`
		Message  struct {
			Provider json.RawMessage `json:"provider"`
		} `json:"message"`
		Response struct {
			Provider json.RawMessage `json:"provider"`
		} `json:"response"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	for _, raw := range []json.RawMessage{v.Provider, v.Message.Provider, v.Response.Provider} {
		var s string // a request's provider options echoed back are an object
		if json.Unmarshal(raw, &s) == nil {
			if s = strings.TrimSpace(s); s != "" && len(s) <= 64 {
				return s
			}
		}
	}
	return ""
}

// UpstreamStop is why a reply (a JSON body, or one event of its stream)
// says it ended, in the upstream's own words: an Anthropic stop_reason, a
// Chat finish_reason, a Responses reply's status and the reason it was
// incomplete. Kept with the request, so a reply that ended too soon shows
// what the upstream said of it — a relay's "end_turn" after a few words,
// or nothing at all (蓝猫 on Discord). "" when this one says none.
func UpstreamStop(b []byte) string {
	if !wirejson.BodyHas(b, `stop_reason"`) && !wirejson.BodyHas(b, `finish_reason"`) && !wirejson.BodyHas(b, `"response.`) {
		return ""
	}
	var v struct {
		Type       string `json:"type"`
		StopReason string `json:"stop_reason"`
		Delta      struct {
			StopReason string `json:"stop_reason"`
		} `json:"delta"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Response struct {
			Status            string `json:"status"`
			IncompleteDetails *struct {
				Reason string `json:"reason"`
			} `json:"incomplete_details"`
		} `json:"response"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	switch {
	case v.Delta.StopReason != "":
		return v.Delta.StopReason
	case v.StopReason != "":
		return v.StopReason
	case strings.HasPrefix(v.Type, "response.") && v.Response.Status != "" && v.Response.Status != "in_progress" && v.Response.Status != "queued":
		if d := v.Response.IncompleteDetails; d != nil && d.Reason != "" {
			return v.Response.Status + ": " + d.Reason
		}
		return v.Response.Status
	}
	for _, c := range v.Choices {
		if c.FinishReason != "" {
			return c.FinishReason
		}
	}
	return ""
}

// ReplyEnds says whether an upstream's event ends the reply, read as the
// protocol it was asked in, stop being what UpstreamStop read of it: an
// Anthropic message_stop or error, or a message_delta's stop_reason; a
// Responses response.completed, response.incomplete, response.failed or
// error; a Gemini chunk's finishReason (GeminiEnds); a Chat
// finish_reason. Another protocol's end, or Anthropic's events with their
// type left out, end nothing: the decoder reads nothing of them, and a
// stream told whole on one became a completed reply that said nothing,
// which the agent took as its turn's end and didn't ask again (#1933).
func ReplyEnds(proto provider.Protocol, data, stop string) bool {
	switch {
	case proto == provider.Anthropic:
		t := EventType(data)
		return t == "message_stop" || t == "error" || t == "message_delta" && stop != ""
	case proto == provider.Responses:
		t := EventType(data)
		return t == "error" || strings.HasPrefix(t, "response.") && (LastEvent(t) || stop != "")
	case GeminiKin(proto):
		return stop != "" || GeminiEnds([]byte(data))
	}
	return stop != ""
}

// LastEvent reports whether an SSE event type ends a stream.
func LastEvent(t string) bool {
	switch t {
	case "message_stop", "error", "response.completed", "response.incomplete", "response.failed":
		return true
	}
	return false
}

// GeminiEnds reports whether a Gemini/Code Assist stream chunk terminates the
// reply (either via a candidate finishReason or by carrying no candidates).
func GeminiEnds(data []byte) bool {
	if !wirejson.BodyHas(data, `"finishReason"`) && wirejson.BodyHas(data, `"candidates"`) {
		return false
	}
	type chunk struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
	}
	var ch struct {
		chunk
		Response *chunk `json:"response"`
	}
	if json.Unmarshal(data, &ch) != nil {
		return false
	}
	c := ch.chunk
	if ch.Response != nil {
		c = *ch.Response
	}
	if len(c.Candidates) == 0 {
		return true
	}
	for _, cand := range c.Candidates {
		if cand.FinishReason != "" {
			return true
		}
	}
	return false
}

// GeminiKin reports whether the Gemini decoder reads the upstream stream.
// Gemini endpoints and Code Assist share that decoder.
func GeminiKin(actual provider.Protocol) bool {
	return actual == provider.Gemini || actual == provider.CodeAssist
}

// EventType is an event's own "type", "" when it names none.
func EventType(data string) string {
	var v struct {
		Type json.RawMessage `json:"type"`
	}
	var t string
	if json.Unmarshal([]byte(data), &v) != nil || json.Unmarshal(v.Type, &t) != nil {
		return ""
	}
	return t
}

// CarriedError is the error an upstream's event carries where its
// protocol's decoder can't read it: an error that is a string,
// {"type":"error","error":"…"} (#1933), or one whose other fields aren't
// the shape the protocol gives them. Read as nothing, the stream went on
// to end as a whole reply with nothing in it, and the agent didn't try
// again. ok is false for an event that carries no error.
func CarriedError(data string) (ev Event, ok bool) {
	var v struct {
		Type     json.RawMessage `json:"type"`
		Error    json.RawMessage `json:"error"`
		Response json.RawMessage `json:"response"`
	}
	if json.Unmarshal([]byte(data), &v) != nil {
		return Event{}, false
	}
	var t string
	json.Unmarshal(v.Type, &t)
	var r struct {
		Error json.RawMessage `json:"error"`
	}
	json.Unmarshal(v.Response, &r)
	if t != "error" && t != "response.failed" && !wirejson.Carries(v.Error) && !wirejson.Carries(r.Error) {
		return Event{}, false
	}
	code, status, said := FilterRefused(data)
	if status == 0 {
		// the status the error names for itself (#4855)
		status = cmp.Or(NamedStatusOf(r.Error), NamedStatusOf(v.Error))
	}
	return Event{Kind: KError, Text: StreamErrorText(data, r.Error, v.Error), Code: code, Status: status, Said: said}, true
}

// StreamErrorText is what an upstream's error event says: the message of
// the first of errs that has one (an object's message or type, or a
// string), else the event as provider.APIError reads it. Never "": an
// error said with no words is still told as one.
func StreamErrorText(data string, errs ...json.RawMessage) string {
	for _, raw := range errs {
		if !wirejson.Carries(raw) {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if s = strings.TrimSpace(s); s != "" {
				return s
			}
			continue
		}
		var e struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		}
		if json.Unmarshal(raw, &e) == nil {
			if m := strings.TrimSpace(e.Message); m != "" {
				return m
			}
			if e.Type != "" {
				return e.Type
			}
		}
	}
	return provider.APIError([]byte(data), "the upstream reported an error")
}
