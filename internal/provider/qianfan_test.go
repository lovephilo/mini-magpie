package provider

import (
	"testing"
)

func TestQianfanTokenPlan(t *testing.T) {
	p, err := FromPreset("baidu-qianfan")
	if err != nil {
		t.Fatal(err)
	}
	// the plan's own endpoints, one base per protocol family; the plans
	// serve no model list, so the preset's models are the picker's list
	if p.Chat != "https://qianfan.baidubce.com/v2/tokenplan/personal" || p.Responses != p.Chat ||
		p.Anthropic != "https://qianfan.baidubce.com/anthropic/tokenplan/personal" {
		t.Fatalf("endpoints: %q %q %q", p.Chat, p.Responses, p.Anthropic)
	}
	// the personal and the enterprise plan and pay as you go, each plan's
	// bases under its own path; pay as you go at the v2 root serves its
	// model list, and its keys are made on the IAM page
	for _, r := range Preset("baidu-qianfan").Regions {
		var chat, anthropic string
		switch r.ID {
		case "personal":
			chat, anthropic = "https://qianfan.baidubce.com/v2/tokenplan/personal", "https://qianfan.baidubce.com/anthropic/tokenplan/personal"
		case "team":
			chat, anthropic = "https://qianfan.baidubce.com/v2/tokenplan/team", "https://qianfan.baidubce.com/anthropic/tokenplan/team"
		case "api":
			chat, anthropic = "https://qianfan.baidubce.com/v2", "https://qianfan.baidubce.com/anthropic"
		default:
			t.Fatalf("region: %+v", r)
		}
		if r.Chat != chat || r.Responses != chat || r.Anthropic != anthropic {
			t.Fatalf("region %s: %q %q %q", r.ID, r.Chat, r.Responses, r.Anthropic)
		}
		if r.ID == "api" && r.KeysURL != "https://console.bce.baidu.com/iam/#/iam/apikey/list" {
			t.Fatalf("pay as you go keys: %q", r.KeysURL)
		}
	}
	if len(Preset("baidu-qianfan").Regions) != 3 {
		t.Fatalf("regions: %d", len(Preset("baidu-qianfan").Regions))
	}
	// the id the preset carried its first day still names it, and a
	// provider saved under it is the preset since renamed
	old, err := FromPreset("qianfan-token-plan")
	if err != nil || old.ID != "baidu-qianfan" {
		t.Fatalf("old id: %v %+v", err, old)
	}
	if p := normalize(Provider{Preset: "qianfan-token-plan"}); p.Preset != "baidu-qianfan" {
		t.Fatalf("normalized: %+v", p)
	}
	// a plan's Get-a-key link is the preset's own page, pay as you go's
	// the IAM page its keys are made on, taken from the region its
	// endpoints sit at
	planAt := normalize(Provider{Preset: "baidu-qianfan",
		Chat: "https://qianfan.baidubce.com/v2/tokenplan/personal", Anthropic: "https://qianfan.baidubce.com/anthropic/tokenplan/personal"})
	if planAt.KeysURL != Preset("baidu-qianfan").KeysURL {
		t.Fatalf("plan keys: %q", planAt.KeysURL)
	}
	apiAt := normalize(Provider{Preset: "baidu-qianfan",
		Chat: "https://qianfan.baidubce.com/v2", Anthropic: "https://qianfan.baidubce.com/anthropic"})
	if apiAt.KeysURL != "https://console.bce.baidu.com/iam/#/iam/apikey/list" {
		t.Fatalf("pay as you go keys: %q", apiAt.KeysURL)
	}
}
