package agent

import (
	"github.com/lovephilo/mini-magpie/internal/gateway"
)

// openCodeModelList is the models of magpie's block (its "models", an
// orderedJSON) as the plugin reads them.
func openCodeModelList(block any) []gateway.OpenCodeModel {
	b, _ := block.(map[string]any)
	ms, _ := b["models"].(orderedJSON)
	out := make([]gateway.OpenCodeModel, 0, len(ms))
	for _, p := range ms {
		out = append(out, gateway.OpenCodeModel{ID: p.k, Entry: p.v})
	}
	return out
}

func openCodeModels(id string, two bool) []gateway.OpenCodeModel {
	block := magpieProviderJSONAt("opencode", id, gateway.URL())
	if two {
		block = openCodeNative(block)
	}
	return openCodeModelList(block)
}

func init() {
	gateway.SetOpenCodeModels(func(two bool) []gateway.OpenCodeModel {
		return openCodeModels("opencode", two)
	})
}
