package protocol

import (
	"strconv"

	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/tidwall/gjson"
)

// AddSystem returns body (in from's wire format) with text appended after its
// existing system prompt without disturbing earlier cached prefixes.
func AddSystem(from provider.Protocol, body []byte, text string) []byte {
	if text == "" || !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return body
	}
	switch from {
	case provider.Anthropic:
		return addSystemAnthropic(body, text)
	case provider.Chat:
		return addSystemChat(body, text)
	case provider.Responses:
		return addSystemResponses(body, text)
	case provider.Gemini:
		return addSystemGemini(body, text)
	}
	return body
}

func addSystemAnthropic(body []byte, text string) []byte {
	s := gjson.GetBytes(body, "system")
	switch {
	case !s.Exists():
		return WithTopField(body, "system", NoteQuoted(text))
	case s.Type == gjson.Null:
		return Spliced(body, s, NoteQuoted(text))
	case s.Type == gjson.String:
		return Spliced(body, s, NoteQuoted(WithLine(s.String(), text)))
	case s.IsArray():
		if len(s.Array()) == 0 {
			return Spliced(body, s, NoteQuoted(text))
		}
		return Appended(body, s, NoteJSON(map[string]any{"type": "text", "text": "\n\n" + text}))
	}
	return body
}

func addSystemChat(body []byte, text string) []byte {
	msgs := gjson.GetBytes(body, "messages")
	if !msgs.IsArray() {
		return body
	}
	last := -1
	for i, m := range msgs.Array() {
		if !IsSystemRole(m) {
			break
		}
		last = i
	}
	if last < 0 {
		return Prepended(body, msgs, NoteJSON(map[string]any{"role": "system", "content": text}))
	}
	c := gjson.GetBytes(body, "messages."+strconv.Itoa(last)+".content")
	switch {
	case c.Type == gjson.String:
		return Spliced(body, c, NoteQuoted(WithLine(c.String(), text)))
	case c.IsArray():
		return Appended(body, c, NoteJSON(map[string]any{"type": "text", "text": "\n\n" + text}))
	case c.Type == gjson.Null:
		return Spliced(body, c, NoteQuoted(text))
	}
	return body
}

func addSystemResponses(body []byte, text string) []byte {
	if gjson.GetBytes(body, "previous_response_id").String() != "" {
		return body
	}
	in := gjson.GetBytes(body, "input")
	dev := NoteJSON(map[string]any{"type": "message", "role": "developer", "content": []any{map[string]any{"type": "input_text", "text": text}}})
	if in.Type == gjson.String {
		user := NoteJSON(map[string]any{"role": "user", "content": in.String()})
		return Spliced(body, in, []byte("["+string(dev)+","+string(user)+"]"))
	}
	if !in.IsArray() {
		return body
	}
	last := -1
	for i, item := range in.Array() {
		if !IsSystemRole(item) || (item.Get("type").Exists() && item.Get("type").String() != "message") {
			break
		}
		last = i
	}
	if last < 0 {
		return Prepended(body, in, dev)
	}
	after := gjson.GetBytes(body, "input."+strconv.Itoa(last))
	if !At(body, after) {
		return body
	}
	return InsertAt(body, after.Index+len(after.Raw), ","+string(dev))
}

func addSystemGemini(body []byte, text string) []byte {
	part := NoteJSON(map[string]any{"parts": []any{map[string]any{"text": text}}})
	for _, key := range []string{"systemInstruction", "system_instruction"} {
		si := gjson.GetBytes(body, key)
		if !si.Exists() || si.Type == gjson.Null {
			continue
		}
		parts := gjson.GetBytes(body, key+".parts")
		switch {
		case parts.IsArray() && len(parts.Array()) > 0:
			return Appended(body, parts, NoteJSON(map[string]any{"text": "\n\n" + text}))
		case parts.IsArray():
			return Appended(body, parts, NoteJSON(map[string]any{"text": text}))
		}
		return body
	}
	for _, key := range []string{"systemInstruction", "system_instruction"} {
		if si := gjson.GetBytes(body, key); si.Type == gjson.Null && si.Exists() {
			return Spliced(body, si, part)
		}
	}
	return WithTopField(body, "systemInstruction", part)
}
