package gateway

import (
	"reflect"
	"testing"

	"github.com/tidwall/gjson"
)

// Claude Code sends this tool only inline, not also in the top-level tools.
// OpenCode Go's DeepSeek replies 422 "Endpoint is unavailable." to it,
// while the same definition in tools succeeds (2026-10-15).
const inlineFeedback = `{"type":"tool_addition","tool":{"type":"tool_definition","definition":{"name":"SendFeedback","description":"Send feedback","input_schema":{"type":"object","properties":{"message":{"type":"string"}},"required":["message"]}}}}`

func TestDeferredInlineDefinitionPreserved(t *testing.T) {
	for _, tc := range []struct {
		name, tools, want string
	}{
		{"inline only", "", gjson.Get(inlineFeedback, "tool.definition").Raw},
		{"existing definition wins", `,"tools":[{"name":"SendFeedback","description":"current definition","input_schema":{"type":"object"}}]`, `{"name":"SendFeedback","description":"current definition","input_schema":{"type":"object"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"model":"m"` + tc.tools + `,"messages":[{"role":"user","content":[` + inlineFeedback + `]},` + ccSearchResult + `,{"role":"user","content":[` + inlineFeedback + `,{"type":"text","text":"continue"}]}]}`
			got := string(withoutDeferredTools([]byte(body)))
			if tools := gjson.Get(got, "tools").Array(); len(tools) != 1 || !reflect.DeepEqual(tools[0].Value(), gjson.Parse(tc.want).Value()) {
				t.Fatalf("tools lost or duplicated: %s", got)
			}
			if len(gjson.Get(got, "messages").Array()) != 3 || gjson.Get(got, "messages.1.content.0.content.0.tool_name").String() != "Read" || gjson.Get(got, "messages.2.content.0.text").String() != "continue" {
				t.Fatalf("conversation or ToolSearch result changed: %s", got)
			}
		})
	}
}
