package protocol

import "encoding/json"

// SetArgString writes m[k], a string of arguments, through f, and says whether it
// changed.
func SetArgString(m map[string]any, k string, f func(string) string) bool {
	s, ok := m[k].(string)
	if !ok {
		return false
	}
	if out := f(s); out != s {
		m[k] = out
		return true
	}
	return false
}

// CallKeyOf is the key a Responses argument event's call is streamed under:
// its item id, or where it is in the output.
func CallKeyOf(ev map[string]any) string {
	if id, _ := ev["item_id"].(string); id != "" {
		return id
	}
	return "#" + JSONText(ev["output_index"])
}

func JSONText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
