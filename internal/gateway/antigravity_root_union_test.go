package gateway

import (
	"encoding/json"
	"testing"

	"github.com/tidwall/gjson"
)

// rgSchema is Philo's rg tool as #4046 (imuxin) gave it: an object root
// with its properties and a sibling oneOf that only says which of them
// may be given together.
const rgSchema = `{"type":"object","properties":{"pattern":{"type":"string"},"cursor":{"type":"string"}},"oneOf":[{"required":["pattern"],"not":{"required":["cursor"]}},{"required":["cursor"],"not":{"required":["pattern"]}}]}`

// The other converter that takes a union off a tool's root,
// provider.ObjectRoot (Anthropic's objectSchema, and the fold for xAI and
// the upstreams that refuse a root union), keeps the same tool an object
// with both its fields: its constraint-only branches are passed over.
func TestObjectSchemaRootOneOfKeepsObject(t *testing.T) {
	ps := gjson.ParseBytes(objectSchema(json.RawMessage(rgSchema)))
	if ps.Get("type").String() != "object" || !ps.Get("properties.pattern").Exists() || !ps.Get("properties.cursor").Exists() || ps.Get("oneOf").Exists() || ps.Get("required").Exists() {
		t.Fatalf("got %s", ps.Raw)
	}
}
