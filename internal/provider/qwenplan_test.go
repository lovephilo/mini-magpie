package provider

import (
	"slices"
	"testing"
)

// Qwen Cloud (judi0713 on Discord), Alibaba's international Qwen platform:
// pay as you go at {region}.maas.qwencloudapi.com in six regions and its
// Token Plan at token-plan.maas.qwencloudapi.com, each on keys of its own,
// as docs.qwencloud.com's "Regions and endpoints" gives them. No real Qwen
// Cloud key was tried.
func TestQwenCloud(t *testing.T) {
	p, err := FromPreset("qwencloud-token-plan")
	if err != nil {
		t.Fatal(err)
	}
	if p.Chat != "https://token-plan.maas.qwencloudapi.com/compatible-mode/v1" || p.Anthropic != "https://token-plan.maas.qwencloudapi.com/apps/anthropic" {
		t.Fatalf("plan's endpoints: %q %q", p.Chat, p.Anthropic)
	}

	p, err = FromPreset("qwencloud")
	if err != nil {
		t.Fatal(err)
	}
	if p.Chat != "https://ap-southeast-1.maas.qwencloudapi.com/compatible-mode/v1" || p.Anthropic != "https://ap-southeast-1.maas.qwencloudapi.com/apps/anthropic" {
		t.Fatalf("pay as you go's endpoints: %q %q", p.Chat, p.Anthropic)
	}
	pr := Preset("qwencloud")
	var ids []string
	for _, r := range pr.Regions {
		ids = append(ids, r.ID)
		if r.Chat != "https://"+r.ID+".maas.qwencloudapi.com/compatible-mode/v1" || r.Anthropic != "https://"+r.ID+".maas.qwencloudapi.com/apps/anthropic" {
			t.Errorf("region %s: %q %q", r.ID, r.Chat, r.Anthropic)
		}
	}
	if want := []string{"ap-southeast-1", "us-east-1", "eu-central-1", "ap-northeast-1", "cn-hongkong", "cn-beijing"}; !slices.Equal(ids, want) {
		t.Fatalf("regions %v, want %v", ids, want)
	}
	if pr.Regions[0].Chat != pr.Chat {
		t.Fatal("the first region isn't the default")
	}
	q := presetInRegion(t, "qwencloud", "us-east-1")
	if q.Chat != "https://us-east-1.maas.qwencloudapi.com/compatible-mode/v1" {
		t.Fatalf("preset region: %+v", q)
	}
}
