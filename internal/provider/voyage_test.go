package provider

import (
	"testing"
)

// Voyage AI's preset (heatonz on Discord): api.voyageai.com/v1 with a
// key, no list to ask, its embedding and rerank models named by the
// preset and marked so, none of them a chat model.
func TestVoyagePreset(t *testing.T) {
	detectHome(t)
	p, err := FromPreset("voyage")
	if err != nil {
		t.Fatal(err)
	}
	if p.Chat != "https://api.voyageai.com/v1" || p.Responses != "" || p.Anthropic != "" || p.Icon != "voyage-color" || p.KeysURL != "https://dashboard.voyageai.com/organization/api-keys" {
		t.Fatalf("preset %+v", p)
	}
	if pr := Preset("voyage"); pr.Kind != KindVendor || pr.NoKey {
		t.Fatalf("preset def %+v", pr)
	}
}
