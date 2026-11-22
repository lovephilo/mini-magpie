package provider

import (
	"testing"
)

func TestHuaweiCloudTokenPlan(t *testing.T) {
	p, err := FromPreset("huaweicloud")
	if err != nil {
		t.Fatal(err)
	}
	// the Token Plan's own endpoints by default: its quota isn't spent at
	// MaaS's pay-as-you-go ones; no Responses, which neither serves
	if p.Chat != "https://api.modelarts-maas.com/plan/v2" || p.Anthropic != "https://api.modelarts-maas.com/plan/anthropic" || p.Responses != "" {
		t.Fatalf("endpoints: %q %q %q", p.Chat, p.Responses, p.Anthropic)
	}
	pr := Preset("huaweicloud")
	if len(pr.Regions) != 2 || pr.Regions[0].Chat != pr.Chat || pr.Regions[0].Anthropic != pr.Anthropic ||
		pr.Regions[1].Chat != "https://api.modelarts-maas.com/openai/v1" || pr.Regions[1].Anthropic != "https://api.modelarts-maas.com/anthropic" {
		t.Fatalf("plans: %+v", pr.Regions)
	}
}
