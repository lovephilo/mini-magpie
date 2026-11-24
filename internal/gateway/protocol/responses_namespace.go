package protocol

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/provider"

	"github.com/lovephilo/mini-magpie/internal/gateway/wirejson"
)

// namespacedIn records the namespaced functions a Responses client offered
// or previously called.
func NamespacedIn(body []byte) map[string]NSTool {
	if !wirejson.BodyHas(body, `"namespace"`) {
		return nil
	}
	var q struct {
		Tools []ResponsesTool `json:"tools"`
		Input json.RawMessage `json:"input"`
	}
	if json.Unmarshal(body, &q) != nil {
		return nil
	}
	var items []struct {
		Type      string `json:"type"`
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	}
	json.Unmarshal(q.Input, &items)
	named := map[string]NSTool{}
	add := func(space, name string) {
		if space != "" && space != LiteNamespace && name != "" {
			named[flatName(space, name)] = NSTool{Namespace: space, Name: name}
		}
	}
	for _, t := range q.Tools {
		if t.Type == "namespace" {
			for _, nt := range t.Tools {
				if nt.Type == "function" {
					add(t.Name, nt.Name)
				}
			}
		}
	}
	for _, it := range items {
		if it.Type != "custom_tool_call" {
			add(it.Namespace, it.Name)
		}
	}
	if len(named) == 0 {
		return nil
	}
	return named
}

// nsTidy marks sealed arguments and restores names changed for ChatGPT
// in relayed Responses replies.
type NSTidy struct {
	Named map[string]NSTool
	// Back maps a declared tool's name a ChatGPT account was given in its
	// place to the agent's own (codexRenamedIn)
	Back map[string]string
	SSE  bool
	buf  []byte
}

func (t *NSTidy) Write(b []byte) []byte {
	t.buf = append(t.buf, b...)
	if !t.SSE {
		return nil
	}
	i := bytes.LastIndexByte(t.buf, '\n')
	if i < 0 {
		return nil
	}
	out := t.lines(t.buf[:i+1])
	t.buf = append(t.buf[:0], t.buf[i+1:]...)
	return out
}

func (t *NSTidy) Flush() []byte {
	b := t.buf
	t.buf = nil
	if !t.SSE {
		if out, ok := t.restore(b); ok {
			return out
		}
		return b
	}
	return t.lines(b)
}

func (t *NSTidy) lines(b []byte) []byte {
	if !t.carries(b) {
		return append([]byte(nil), b...)
	}
	var out []byte
	for len(b) > 0 {
		line := b
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			line, b = b[:i+1], b[i+1:]
		} else {
			b = nil
		}
		body := bytes.TrimRight(line, "\r\n")
		data, ok := bytes.CutPrefix(body, []byte("data:"))
		if !ok || !t.carries(data) {
			out = append(out, line...)
			continue
		}
		nb, ok := t.restore(data)
		if !ok {
			out = append(out, line...)
			continue
		}
		out = append(append(append(out, "data: "...), nb...), line[len(body):]...)
	}
	return out
}

// restore is an event, or a whole reply, with its namespaced calls named
// as Codex knows them, and whether there was one.
func (t *NSTidy) restore(data []byte) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var ev map[string]any
	if dec.Decode(&ev) != nil || ev == nil {
		return nil, false
	}
	changed := false
	if it, _ := ev["item"].(map[string]any); t.call(it) {
		changed = true
	}
	res, _ := ev["response"].(map[string]any)
	if res == nil && ev["object"] == "response" {
		res = ev
	}
	if res != nil {
		out, _ := res["output"].([]any)
		for _, it := range out {
			if im, _ := it.(map[string]any); t.call(im) {
				changed = true
			}
		}
	}
	if !changed {
		return nil, false
	}
	nb, err := wirejson.MarshalPlain(ev)
	if err != nil {
		return nil, false
	}
	return nb, true
}

// carries reports whether b may hold a function or custom tool call whose
// name can be restored.
func (t *NSTidy) carries(b []byte) bool {
	return wirejson.BodyHas(b, `"function_call"`) || t.Back != nil && wirejson.BodyHas(b, `"custom_tool_call"`)
}

// call restores a tool name changed for ChatGPT or identifies which
// arguments a namespaced function call sealed
// (sealedArgs): Codex reads a namespaced call without the list as sealed,
// and the plain-text task would reach its subagent as ciphertext.
func (t *NSTidy) call(it map[string]any) bool {
	if it == nil || it["type"] != "function_call" && it["type"] != "custom_tool_call" {
		return false
	}
	name, _ := it["name"].(string)
	if ns, _ := it["namespace"].(string); ns != "" {
		if it["type"] != "function_call" {
			return false
		}
		for _, q := range t.Named {
			if q.Namespace == ns && q.Name == name {
				if _, ok := it["encrypted_function_args"]; !ok {
					args, _ := it["arguments"].(string)
					if sealed, ok := SealedArgs(args); ok {
						it["encrypted_function_args"] = sealed
						return true
					}
				}
				break
			}
		}
		return false
	}
	if n, ok := t.Back[name]; ok {
		it["name"] = n
		return true
	}
	return false
}

// sealedArgs is the encrypted_function_args a relayed call's arguments
// say: the names of those the ChatGPT backend sealed (a "gAAAAA…" token,
// nativeSealedAgentPayload), [] when none is. A relay of that backend
// (CPA, Sub2API) seals spawn_agent's, send_message's and followup_task's
// message as the backend does, but leaves the list out; given [] Codex
// handed the token to the other agent as plain text, and a subagent's
// task, or its result to its lead, arrived as ciphertext neither could
// read (brethhbbm on X, oevery and WilliamK7 on #3183). Given the names,
// Codex delivers it sealed, which the relay opens again. ok is false when
// the arguments say nothing yet (a stream's output_item.added, before
// they come) or aren't a JSON object: the call goes on as it came.
func SealedArgs(args string) ([]any, bool) {
	var a map[string]any
	if strings.TrimSpace(args) == "" || json.Unmarshal([]byte(args), &a) != nil || a == nil {
		return nil, false
	}
	sealed := []any{}
	keys := make([]string, 0, len(a))
	for k := range a {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if v, _ := a[k].(string); NativeSealedAgentPayload.MatchString(v) {
			sealed = append(sealed, k)
		}
	}
	return sealed, true
}

// sealsItsOwn says p is OpenAI's own Responses API (openai.com) or a
// ChatGPT account: it answers a namespaced call's seal itself, and its
// replies go back as they came, never given the empty
// encrypted_function_args a relay's are (#3183).
func SealsItsOwn(p provider.Provider) bool {
	return AccountAgent(p) == "codex" || strings.HasSuffix(p.VendorHost(), "openai.com")
}
