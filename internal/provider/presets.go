package provider

import (
	"cmp"
	"slices"
	"strings"
)

// A preset is a vendor magpie already knows: adding one only asks for the key.

// Kind groups presets in the picker.
type Kind string

const (
	KindVendor Kind = "vendor" // the model's own maker
	KindRelay  Kind = "relay"  // an aggregator / API relay reselling many vendors
	KindLocal  Kind = "local"  // something running on this machine
	// KindRemote is another computer's magpie: not a relay, so the add
	// lists give it a heading of its own, after this machine's
	KindRemote Kind = "remote"
)

// Local preset IDs are used to identify existing provider configurations.
const (
	OMLXPreset     = "omlx"
	MLXServePreset = "mlx-serve"
	GPUStackPreset = "gpustack"
)

// PresetDef describes one preset.
type PresetDef struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Icon      string   `json:"icon"`
	Kind      Kind     `json:"kind"`
	Chat      string   `json:"chat,omitempty"`
	Responses string   `json:"responses,omitempty"`
	Anthropic string   `json:"anthropic,omitempty"`
	Decide    string   `json:"decide,omitempty"` // a decision API: the provider only routes (see decide.go)
	Catalog   string   `json:"catalog,omitempty"`
	Website   string   `json:"website,omitempty"`
	SiteHost  string   `json:"siteHost,omitempty"` // a partner's: the host its usemagpie.ai/go Website sends the browser to, which the editor's link reads
	KeysURL   string   `json:"keysUrl,omitempty"`
	NoKey     bool     `json:"noKey,omitempty"`     // local servers: a key is optional
	KeyHint   string   `json:"keyHint,omitempty"`   // the key field's placeholder, when it says more than NoKey's
	Sponsored bool     `json:"sponsored,omitempty"` // shown first, with a tag
	Note      string   `json:"note,omitempty"`      // one line under the name
	Short     string   `json:"short,omitempty"`     // the add sheet's name for it, when Name is long
	Regions   []Region `json:"regions,omitempty"`   // base-URL choices (a relay's regional endpoints, a vendor's plans)
	// RegionLabel names what the Regions choose between, "Region" if unset.
	RegionLabel string `json:"regionLabel,omitempty"`
	// SplitAccounts is set on a partner whose regions are China's and
	// Global's, whose accounts don't work at each other's endpoints (Kimi
	// Code): its region picker says to pick by the account.
	SplitAccounts bool `json:"splitAccounts,omitempty"`
	// HeaderHints name optional request headers the vendor documents, which
	// the editor offers to add; their values are the user's to fill in.
	HeaderHints []string `json:"headerHints,omitempty"`
	// Endpoint is an example of the user's own resource address: the
	// preset gives no URL, and
	// the editor asks for the one the user's resource is at, with
	// EndpointHint under it.
	Endpoint     string `json:"endpoint,omitempty"`
	EndpointHint string `json:"endpointHint,omitempty"`
	// EndpointNeeded is what the editor says when no endpoint was given.
	EndpointNeeded string `json:"endpointNeeded,omitempty"`
	// Hosts: a vendor serving other makers' models as well as its own
	// (Groq, Ollama Cloud), whose list is no maker's word on theirs
	Hosts bool `json:"-"`
}

// Region is one base-URL option of a preset that offers several. The first
// is the default; picking another in the editor swaps the endpoints.
type Region struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Chat      string `json:"chat,omitempty"`
	Responses string `json:"responses,omitempty"`
	Anthropic string `json:"anthropic,omitempty"`
	KeysURL   string `json:"keysUrl,omitempty"`
	// Website, when the region's docs are another page than the preset's,
	// is where the editor's link goes.
	Website  string `json:"website,omitempty"`
	SiteHost string `json:"siteHost,omitempty"` // as PresetDef's
	// Catalog, for a region whose models another models.dev entry names
	// than the preset's (Tencent Cloud's pay as you go, beside its plan's
	// none), is that entry's id.
	Catalog string `json:"catalog,omitempty"`
	// Decide is the region's decision API, for a preset that routes groups
	Decide string `json:"decide,omitempty"`
}

// presets are ordered as they appear in the picker.
var presets = []PresetDef{
	{ID: "anthropic", Name: "Anthropic", Icon: "claude-color", Kind: KindVendor, Catalog: "anthropic",
		Anthropic: "https://api.anthropic.com",
		Website:   "https://console.anthropic.com", KeysURL: "https://console.anthropic.com/settings/keys",
		// a key that reaches several workspaces names the one each request is for
		HeaderHints: []string{"anthropic-workspace-id"}},
	{ID: "openai", Name: "OpenAI", Icon: "openai", Kind: KindVendor, Catalog: "openai",
		Chat: "https://api.openai.com/v1", Responses: "https://api.openai.com/v1",
		Website: "https://platform.openai.com", KeysURL: "https://platform.openai.com/api-keys"},
	{ID: "google", Name: "Google Gemini", Icon: "gemini-color", Kind: KindVendor, Catalog: "google",
		Chat:    "https://generativelanguage.googleapis.com/v1beta/openai",
		Note:    "Gemini Developer API",
		Website: "https://aistudio.google.com", KeysURL: "https://aistudio.google.com/apikey"},
	{ID: "deepseek", Name: "DeepSeek", Icon: "deepseek-color", Kind: KindVendor, Catalog: "deepseek",
		Chat: "https://api.deepseek.com/v1", Responses: "https://api.deepseek.com/v1", Anthropic: "https://api.deepseek.com/anthropic",
		Website: "https://platform.deepseek.com", KeysURL: "https://platform.deepseek.com/api_keys"},
	{ID: "xai", Name: "xAI", Icon: "xai", Kind: KindVendor, Catalog: "xai",
		Chat: "https://api.x.ai/v1", Responses: "https://api.x.ai/v1", Anthropic: "https://api.x.ai",
		Website: "https://console.x.ai", KeysURL: "https://console.x.ai"},
	// Kimi's key pages and sites carry its referral (aff=magpie), as its
	// partner card's do: Kimi sponsors magpie
	{ID: "moonshot", Name: "Kimi", Icon: "kimi", Kind: KindVendor, Catalog: "moonshotai",
		Chat: "https://api.moonshot.ai/v1", Anthropic: "https://api.moonshot.ai/anthropic",
		Website: "https://platform.kimi.ai?aff=magpie", KeysURL: "https://platform.kimi.ai/console/api-keys?aff=magpie"},
	{ID: "moonshot-cn", Name: "Kimi (China)", Icon: "kimi", Kind: KindVendor, Catalog: "moonshotai",
		Chat: "https://api.moonshot.cn/v1", Anthropic: "https://api.moonshot.cn/anthropic",
		Website: "https://platform.kimi.com?aff=magpie", KeysURL: "https://platform.kimi.com/console/api-keys?aff=magpie"},
	// a Kimi Code membership's own endpoints (k3, kimi-for-coding …): Kimi
	// lets members use them from third-party tools, keyed at its console
	{ID: "kimi-code", Name: "Kimi Code", Icon: "kimi", Kind: KindVendor, Catalog: "kimi-code-plan-global",
		Chat: "https://api.kimi.ai/coding/v1", Anthropic: "https://api.kimi.ai/coding",
		Note:    "Membership",
		Website: "https://www.kimi.ai/code?aff=magpie", KeysURL: "https://www.kimi.ai/code/console?aff=magpie"},
	{ID: "kimi-code-cn", Name: "Kimi Code (China)", Icon: "kimi", Kind: KindVendor, Catalog: "kimi-code-plan-cn",
		Chat: "https://api.kimi.com/coding/v1", Anthropic: "https://api.kimi.com/coding",
		Note:    "Membership",
		Website: "https://www.kimi.com/code?aff=magpie", KeysURL: "https://www.kimi.com/code/console?aff=magpie"},
	{ID: "zhipu", Name: "Zhipu GLM", Icon: "zhipu-color", Kind: KindVendor, Catalog: "zhipuai",
		Chat: "https://open.bigmodel.cn/api/paas/v4", Anthropic: "https://open.bigmodel.cn/api/anthropic",
		Website: "https://open.bigmodel.cn", KeysURL: "https://open.bigmodel.cn/usercenter/proj-mgmt/apikeys",
		// a GLM Coding Plan is served at its own OpenAI endpoint: a plan's key
		// sent to the pay-as-you-go one is told it has no balance. The plan
		// serves the Responses API at /api/v1 as well: its tool pages give
		// it for Codex, wire_api = "responses" (#306)
		RegionLabel: "Plan", Regions: []Region{
			{ID: "api", Name: "Pay as you go", Chat: "https://open.bigmodel.cn/api/paas/v4", Anthropic: "https://open.bigmodel.cn/api/anthropic"},
			{ID: "coding", Name: "Coding Plan", Chat: "https://open.bigmodel.cn/api/coding/paas/v4", Responses: "https://open.bigmodel.cn/api/v1", Anthropic: "https://open.bigmodel.cn/api/anthropic"},
		}},
	{ID: "zai", Name: "Z.ai", Icon: "zai", Kind: KindVendor, Catalog: "zhipuai",
		Chat: "https://api.z.ai/api/paas/v4", Anthropic: "https://api.z.ai/api/anthropic",
		Website: "https://z.ai", KeysURL: "https://z.ai/manage-apikey/apikey-list",
		RegionLabel: "Plan", Regions: []Region{
			{ID: "api", Name: "Pay as you go", Chat: "https://api.z.ai/api/paas/v4", Anthropic: "https://api.z.ai/api/anthropic"},
			{ID: "coding", Name: "Coding Plan", Chat: "https://api.z.ai/api/coding/paas/v4", Responses: "https://api.z.ai/api/v1", Anthropic: "https://api.z.ai/api/anthropic"},
		}},
	{ID: "minimax", Name: "MiniMax", Icon: "minimax-color", Kind: KindVendor, Catalog: "minimax",
		Chat: "https://api.minimax.io/v1", Anthropic: "https://api.minimax.io/anthropic",
		Website: "https://platform.minimax.io", KeysURL: "https://platform.minimax.io/user-center/basic-information/interface-key"},
	{ID: "minimax-cn", Name: "MiniMax (China)", Icon: "minimax-color", Kind: KindVendor, Catalog: "minimax",
		Chat: "https://api.minimaxi.com/v1", Anthropic: "https://api.minimaxi.com/anthropic",
		Website: "https://platform.minimaxi.com", KeysURL: "https://platform.minimaxi.com/user-center/basic-information/interface-key"},
	// a Step Plan is served at its own endpoints (step_plan/…), its key
	// refused at the pay-as-you-go ones
	{ID: "stepfun", Name: "StepFun", Icon: "stepfun", Kind: KindVendor, Catalog: "stepfun-ai-step-plan, stepfun-ai",
		Chat: "https://api.stepfun.ai/step_plan/v1", Anthropic: "https://api.stepfun.ai/step_plan",
		Website: "https://platform.stepfun.ai", KeysURL: "https://platform.stepfun.ai/interface-key",
		RegionLabel: "Plan", Regions: []Region{
			{ID: "plan", Name: "Step Plan", Chat: "https://api.stepfun.ai/step_plan/v1", Anthropic: "https://api.stepfun.ai/step_plan"},
			{ID: "api", Name: "Pay as you go", Chat: "https://api.stepfun.ai/v1", Anthropic: "https://api.stepfun.ai"},
		}},
	{ID: "stepfun-cn", Name: "StepFun (China)", Icon: "stepfun", Kind: KindVendor, Catalog: "stepfun-step-plan, stepfun",
		Chat: "https://api.stepfun.com/step_plan/v1", Anthropic: "https://api.stepfun.com/step_plan",
		Website: "https://platform.stepfun.com", KeysURL: "https://platform.stepfun.com/interface-key",
		RegionLabel: "Plan", Regions: []Region{
			{ID: "plan", Name: "Step Plan", Chat: "https://api.stepfun.com/step_plan/v1", Anthropic: "https://api.stepfun.com/step_plan"},
			{ID: "api", Name: "Pay as you go", Chat: "https://api.stepfun.com/v1", Anthropic: "https://api.stepfun.com"},
		}},
	// Keep Xiaomi MiMo's regional endpoints and catalog metadata for
	// editing saved providers. Each Token Plan region lists its own models
	// before the pay-as-you-go catalog. The preset defaults match Plan · China.
	{ID: "xiaomi", Name: "Xiaomi MiMo", Icon: "mimocode", Kind: KindVendor, Catalog: "xiaomi-token-plan-cn, xiaomi",
		Chat: "https://token-plan-cn.xiaomimimo.com/v1", Responses: "https://token-plan-cn.xiaomimimo.com/v1", Anthropic: "https://token-plan-cn.xiaomimimo.com/anthropic",
		Note:    "Token Plan · pay as you go",
		Website: "https://platform.xiaomimimo.com", KeysURL: "https://platform.xiaomimimo.com/token-plan",
		Regions: []Region{
			{ID: "plan-cn", Name: "Plan · China", Chat: "https://token-plan-cn.xiaomimimo.com/v1", Responses: "https://token-plan-cn.xiaomimimo.com/v1", Anthropic: "https://token-plan-cn.xiaomimimo.com/anthropic", Catalog: "xiaomi-token-plan-cn, xiaomi"},
			{ID: "plan-sgp", Name: "Plan · Singapore", Chat: "https://token-plan-sgp.xiaomimimo.com/v1", Responses: "https://token-plan-sgp.xiaomimimo.com/v1", Anthropic: "https://token-plan-sgp.xiaomimimo.com/anthropic", Catalog: "xiaomi-token-plan-sgp, xiaomi"},
			{ID: "plan-ams", Name: "Plan · Europe", Chat: "https://token-plan-ams.xiaomimimo.com/v1", Responses: "https://token-plan-ams.xiaomimimo.com/v1", Anthropic: "https://token-plan-ams.xiaomimimo.com/anthropic", Catalog: "xiaomi-token-plan-ams, xiaomi"},
			{ID: "api", Name: "Pay as you go", Chat: "https://api.xiaomimimo.com/v1", Responses: "https://api.xiaomimimo.com/v1", Anthropic: "https://api.xiaomimimo.com/anthropic", Catalog: "xiaomi"},
		}},
	// Meituan's LongCat API platform (hoobnn on Discord): its own LongCat
	// models at api.longcat.chat, one host for longcat.chat's and
	// longcat.ai's accounts, chat completions and Responses under
	// /openai/v1 and Anthropic messages under /anthropic, a key as a
	// Bearer on both (x-api-key alone is "missing_api_key"); its list is
	// /openai/v1/models (API 文档 api-docs, api/models, cc-switch, read
	// 11-02).
	{ID: "longcat", Name: "LongCat", Icon: "longcat", Kind: KindVendor, Catalog: "longcat",
		Chat: "https://api.longcat.chat/openai/v1", Responses: "https://api.longcat.chat/openai/v1", Anthropic: "https://api.longcat.chat/anthropic",
		Website: "https://longcat.chat/platform/docs/zh/api-docs", KeysURL: "https://longcat.chat/platform/api_keys"},
	// Baidu Qianfan: a personal and an enterprise Token Plan, each at its
	// own endpoints under qianfan.baidubce.com on a key of its own; pay as
	// you go is the v2 API at the host's root, which serves its model list
	// at /v2/models — the plans serve none (their /models is 404), so the
	// models given are the plans' union as each documents them, with
	// deepseek-v4-flash, deepseek-v3.2 and glm-5 the enterprise plan's
	// alone; qianfan-code-latest is whichever the console has picked.
	{ID: "baidu-qianfan", Name: "Baidu Qianfan", Icon: "baiducloud-color", Kind: KindVendor,
		Chat: "https://qianfan.baidubce.com/v2/tokenplan/personal", Responses: "https://qianfan.baidubce.com/v2/tokenplan/personal", Anthropic: "https://qianfan.baidubce.com/anthropic/tokenplan/personal",
		Note:    "Token Plan · pay as you go",
		Website: "https://cloud.baidu.com/doc/qianfan/s/Dmrabu8b6", KeysURL: "https://console.bce.baidu.com/qianfan/resource/token-plan",
		RegionLabel: "Plan", Regions: []Region{
			{ID: "personal", Name: "Token Plan Personal", Chat: "https://qianfan.baidubce.com/v2/tokenplan/personal", Responses: "https://qianfan.baidubce.com/v2/tokenplan/personal", Anthropic: "https://qianfan.baidubce.com/anthropic/tokenplan/personal"},
			{ID: "team", Name: "Token Plan Enterprise", Chat: "https://qianfan.baidubce.com/v2/tokenplan/team", Responses: "https://qianfan.baidubce.com/v2/tokenplan/team", Anthropic: "https://qianfan.baidubce.com/anthropic/tokenplan/team"},
			{ID: "api", Name: "Pay as you go", Chat: "https://qianfan.baidubce.com/v2", Responses: "https://qianfan.baidubce.com/v2", Anthropic: "https://qianfan.baidubce.com/anthropic",
				KeysURL: "https://console.bce.baidu.com/iam/#/iam/apikey/list"},
		},
	},
	// Tencent Cloud (Jorben on Discord: one Tencent Cloud, its plan and
	// pay as you go picked inside it, as Xiaomi MiMo's are), once three
	// presets, whose ids still name it, each at its region (presetAliases):
	//
	// Its Token Plan (TokenHub's subscription): 个人版, a general and a Hy
	// plan on one sk-tp- key, and 企业版 (#1574), a team's monthly plan, its
	// 专业套餐 counted in credits and its 轻享套餐 in tokens. Both are served
	// at the same endpoints on TokenHub's hosts under /plan: chat
	// completions and Responses at /plan/v3, Anthropic messages at
	// /plan/anthropic (个人版 product/1823/130060, 130119, its Codex page
	// 130071 with wire_api "responses"; 企业版 130659), the key telling the
	// plan. 企业版 alone is also sold in Singapore.
	//
	// TokenHub pay as you go: an API key of TokenHub's own (not the plan's
	// sk-tp-), at tokenhub.tencentmaas.com in Guangzhou and
	// tokenhub-intl.tencentmaas.com in Singapore. Each serves chat
	// completions and Responses under /v1 (Responses converted from chat
	// on its side for the models that speak chat alone) and Anthropic
	// messages at /v1/messages, with its list at /v1/models. It serves Hy
	// and other makers' models (DeepSeek, GLM, Kimi, MiniMax, Qwen …):
	// Hosts, and models.dev's tencent-tokenhub for their names and prices.
	{ID: "tencent-cloud", Name: "Tencent Cloud", Icon: "tencentcloud-color", Kind: KindVendor, Hosts: true,
		Chat: "https://tokenhub.tencentmaas.com/plan/v3", Responses: "https://tokenhub.tencentmaas.com/plan/v3", Anthropic: "https://tokenhub.tencentmaas.com/plan/anthropic",
		Note:    "Token Plan · pay as you go",
		Website: "https://cloud.tencent.com/document/product/1823/130060", KeysURL: "https://console.cloud.tencent.com/tokenhub/tokenplan",
		Regions: []Region{
			{ID: "plan", Name: "Plan · China", Chat: "https://tokenhub.tencentmaas.com/plan/v3", Responses: "https://tokenhub.tencentmaas.com/plan/v3", Anthropic: "https://tokenhub.tencentmaas.com/plan/anthropic",
				Website: "https://cloud.tencent.com/document/product/1823/130060", KeysURL: "https://console.cloud.tencent.com/tokenhub/tokenplan",
			},
			{ID: "cn", Name: "Pay as you go · China", Chat: "https://tokenhub.tencentmaas.com/v1", Responses: "https://tokenhub.tencentmaas.com/v1", Anthropic: "https://tokenhub.tencentmaas.com",
				Website: "https://cloud.tencent.com/document/product/1823/130078", KeysURL: "https://console.cloud.tencent.com/tokenhub/apikey", Catalog: "tencent-tokenhub"},
			{ID: "intl", Name: "Pay as you go · Global", Chat: "https://tokenhub-intl.tencentmaas.com/v1", Responses: "https://tokenhub-intl.tencentmaas.com/v1", Anthropic: "https://tokenhub-intl.tencentmaas.com",
				Website: "https://www.tencentcloud.com/document/product/1300/78939", KeysURL: "https://console.tencentcloud.com/tokenhub/apikey", Catalog: "tencent-tokenhub"},
			{ID: "enterprise-intl", Name: "Enterprise plan · Global", Chat: "https://tokenhub-intl.tencentmaas.com/plan/v3", Responses: "https://tokenhub-intl.tencentmaas.com/plan/v3", Anthropic: "https://tokenhub-intl.tencentmaas.com/plan/anthropic",
				Website: "https://cloud.tencent.com/document/product/1823/130659", KeysURL: "https://console.tencentcloud.com/tokenhub/tokenplan",
			},
		}},
	// Huawei Cloud MaaS's Token Plan: personal accounts in 西南-贵阳一, its
	// quota spent only at the plan's own endpoints under /plan (v2 for chat
	// completions, anthropic for messages; its Claude Code, OpenClaw, Cherry
	// Studio and CodeArts pages), a MaaS key to either. No Responses.
	{ID: "huaweicloud", Name: "Huawei Cloud MaaS", Short: "Huawei Cloud", Icon: "huaweicloud-color", Kind: KindVendor,
		Chat: "https://api.modelarts-maas.com/plan/v2", Anthropic: "https://api.modelarts-maas.com/plan/anthropic",
		Note:    "Token Plan · 西南-贵阳一",
		Website: "https://support.huaweicloud.com/Token-plan-maas/tokenplan-maas-0001.html", KeysURL: "https://console.huaweicloud.com/modelarts/?#/model-studio/authmanage",
		RegionLabel: "Plan", Regions: []Region{
			{ID: "plan", Name: "Token Plan", Chat: "https://api.modelarts-maas.com/plan/v2", Anthropic: "https://api.modelarts-maas.com/plan/anthropic"},
			{ID: "api", Name: "Pay as you go", Chat: "https://api.modelarts-maas.com/openai/v1", Anthropic: "https://api.modelarts-maas.com/anthropic"},
		},
	},
	// Volcengine Ark (火山方舟): a Coding Plan's quota is spent only at
	// /api/coding/v3 (chat completions and Responses; its Codex page sets
	// wire_api "responses") and /api/coding (messages), an Agent Plan's only
	// at /api/plan/v3 (chat completions and Responses, its Hermes page) and
	// /api/plan, with a key of its own; pay-as-you-go is /api/v3, which
	// both plans' pages warn bills apart.
	{ID: "volcengine", Name: "Volcengine Ark", Icon: "volcengine-color", Kind: KindVendor,
		Chat: "https://ark.cn-beijing.volces.com/api/coding/v3", Responses: "https://ark.cn-beijing.volces.com/api/coding/v3", Anthropic: "https://ark.cn-beijing.volces.com/api/coding",
		Note:    "火山方舟 · Coding / Agent Plan",
		Website: "https://www.volcengine.com/docs/82379/1925114", KeysURL: "https://ark.volcengine.com/region:cn-beijing/apikey",
		RegionLabel: "Plan", Regions: []Region{
			{ID: "coding", Name: "Coding Plan", Chat: "https://ark.cn-beijing.volces.com/api/coding/v3", Responses: "https://ark.cn-beijing.volces.com/api/coding/v3", Anthropic: "https://ark.cn-beijing.volces.com/api/coding"},
			{ID: "agent", Name: "Agent Plan", Chat: "https://ark.cn-beijing.volces.com/api/plan/v3", Responses: "https://ark.cn-beijing.volces.com/api/plan/v3", Anthropic: "https://ark.cn-beijing.volces.com/api/plan"},
			{ID: "api", Name: "Pay as you go", Chat: "https://ark.cn-beijing.volces.com/api/v3", Responses: "https://ark.cn-beijing.volces.com/api/v3"},
		},
	},
	{ID: "qwen", Name: "Qwen", Icon: "qwen-color", Kind: KindVendor, Catalog: "alibaba",
		Chat: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1", Anthropic: "https://dashscope-intl.aliyuncs.com/apps/anthropic",
		Note:    "DashScope · intl",
		Website: "https://modelstudio.console.alibabacloud.com", KeysURL: "https://modelstudio.console.alibabacloud.com/?tab=playground#/api-key"},
	{ID: "qwen-cn", Name: "Qwen (China)", Icon: "qwen-color", Kind: KindVendor, Catalog: "alibaba",
		Chat: "https://dashscope.aliyuncs.com/compatible-mode/v1", Anthropic: "https://dashscope.aliyuncs.com/apps/anthropic",
		Note:    "DashScope · China",
		Website: "https://bailian.console.aliyun.com", KeysURL: "https://bailian.console.aliyun.com/?tab=model#/api-key"},
	// Alibaba's Token Plan is sold twice, each on a key of its own (sk-sp-)
	// that only its own host takes, serving chat completions and Anthropic
	// messages: on the Qwen AI platform (platform.qianwenai.com) at
	// token-plan.maas.qianwenaiapi.com, and on Alibaba Cloud Bailian
	// (bailian.console.aliyun.com) at token-plan.cn-beijing.maas.aliyuncs.com
	// (#1506).
	{ID: "qwen-token-plan", Name: "Qwen Token Plan", Short: "Qwen Plan", Icon: "qwen-color", Kind: KindVendor,
		Chat: "https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1", Anthropic: "https://token-plan.maas.qianwenaiapi.com/apps/anthropic",
		Note:    "Qwen AI platform · subscription",
		Website: "https://platform.qianwenai.com/docs/token-plan/overview", KeysURL: "https://platform.qianwenai.com/home/analytics/token-plan/individual",
	},
	// Bailian's also answers its decision model, decision-model-preview, on
	// System One at /compatible-mode/v1/systemone with the same key
	// (token-plan-decision-model; the personal plan only), so a routing
	// group can be classified by it
	{ID: "bailian-token-plan", Name: "Bailian Token Plan", Short: "Bailian Plan", Icon: "bailian-color", Kind: KindVendor,
		Chat: "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1", Anthropic: "https://token-plan.cn-beijing.maas.aliyuncs.com/apps/anthropic",
		Decide:  "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1",
		Note:    "Alibaba Cloud Bailian · subscription",
		Website: "https://help.aliyun.com/zh/model-studio/token-plan-overview", KeysURL: "https://bailian.console.aliyun.com/cn-beijing/subscription/token-plan/personal",
	},
	// Alibaba Cloud's international Token Plan is hosted in Singapore.
	{ID: "alibaba-token-plan", Name: "Alibaba Cloud Token Plan", Short: "Alibaba Plan", Icon: "bailian-color", Kind: KindVendor,
		Chat: "https://token-plan.ap-southeast-1.maas.aliyuncs.com/compatible-mode/v1", Anthropic: "https://token-plan.ap-southeast-1.maas.aliyuncs.com/apps/anthropic",
		Note:    "Alibaba Cloud Model Studio · subscription",
		Website: "https://www.alibabacloud.com/help/en/model-studio/token-plan-personal-quick-start", KeysURL: "https://modelstudio.console.alibabacloud.com/ap-southeast-1/?tab=globalset#/efm/token_plan",
	},
	// Qwen Cloud (qwencloud.com) is Alibaba's international Qwen platform,
	// on keys of its own made at home.qwencloud.com, at
	// {region}.maas.qwencloudapi.com (docs.qwencloud.com, "Regions and
	// endpoints"): pay as you go (sk-ws- keys, each kept to its region) in
	// six regions, Singapore the default, and the Token Plan (sk-sp- keys)
	// at token-plan.maas.qwencloudapi.com, Singapore only. Each key gets 401
	// at the other's host, so the plan is a preset of its own as Alibaba's
	// other two are.
	{ID: "qwencloud-token-plan", Name: "Qwen Cloud Token Plan", Short: "Qwen Cloud Plan", Icon: "qwen-color", Kind: KindVendor,
		Chat: "https://token-plan.maas.qwencloudapi.com/compatible-mode/v1", Anthropic: "https://token-plan.maas.qwencloudapi.com/apps/anthropic",
		Note:    "Qwen Cloud · subscription",
		Website: "https://docs.qwencloud.com/token-plan/overview", KeysURL: "https://home.qwencloud.com/analytics/token-plan/individual",
	},
	{ID: "qwencloud", Name: "Qwen Cloud", Icon: "qwen-color", Kind: KindVendor, Catalog: "alibaba",
		Chat: qwenCloudChat("ap-southeast-1"), Anthropic: qwenCloudAnthropic("ap-southeast-1"),
		Note:    "Qwen Cloud · pay as you go",
		Website: "https://docs.qwencloud.com/developer-guides/getting-started/regions", KeysURL: "https://home.qwencloud.com/api-keys",
		Regions: qwenCloudRegions("ap-southeast-1", "us-east-1", "eu-central-1", "ap-northeast-1", "cn-hongkong", "cn-beijing")},
	{ID: "mistral", Name: "Mistral", Icon: "mistral-color", Kind: KindVendor, Catalog: "mistral",
		Chat:    "https://api.mistral.ai/v1",
		Website: "https://console.mistral.ai", KeysURL: "https://console.mistral.ai/api-keys"},
	// Voyage AI makes embedding and rerank models alone, at
	// api.voyageai.com/v1/embeddings and /v1/rerank with a Bearer key
	// (docs.voyageai.com/reference/embeddings-api, reranker-api, read
	// 11-06). It has no /models, so its models are the docs' (pricing,
	// embeddings, reranker): the current ones first, then the older ones
	// it still serves. Its contextualized and multimodal embeddings are on
	// APIs of their own, which magpie doesn't serve. heatonz on Discord.
	{ID: "voyage", Name: "Voyage AI", Icon: "voyage-color", Kind: KindVendor,
		Chat:    "https://api.voyageai.com/v1",
		Website: "https://docs.voyageai.com", KeysURL: "https://dashboard.voyageai.com/organization/api-keys",
	},
	{ID: "groq", Name: "Groq", Icon: "groq", Kind: KindVendor, Catalog: "groq", Hosts: true,
		Chat: "https://api.groq.com/openai/v1", Responses: "https://api.groq.com/openai/v1",
		Website: "https://console.groq.com", KeysURL: "https://console.groq.com/keys"},
	// Ollama's own hosted models: the local server's API, at ollama.com with
	// a key. Its decision models (Clef), served at /v1/systemone, are the
	// ones its /api/tags gives the "decision" capability (ollama_decide.go)
	{ID: "ollama-cloud", Name: "Ollama Cloud", Icon: "ollama", Kind: KindVendor, Catalog: "ollama-cloud", Hosts: true,
		Chat: "https://ollama.com/v1", Anthropic: "https://ollama.com",
		Decide:  "https://ollama.com/v1",
		Note:    "cloud models, with an API key",
		Website: "https://docs.ollama.com/cloud", KeysURL: "https://ollama.com/settings/keys"},
	// Nous Research's Nous Portal (#392): its own Hermes models and other
	// makers', at inference-api.nousresearch.com/v1, OpenAI's chat
	// completions with a Portal API key as a Bearer (Hermes Agent's
	// nous-api provider, NOUS_API_KEY). Its /v1/messages serves only the
	// anthropic/* models, so Claude Code's requests are translated to chat
	// completions for every model. Model ids are vendor/model, as its
	// /v1/models lists them.
	{ID: "nous", Name: "Nous Portal", Icon: "nousresearch", Kind: KindVendor, Hosts: true,
		Chat:    "https://inference-api.nousresearch.com/v1",
		Note:    "Nous Research · Hermes and other models",
		Website: "https://portal.nousresearch.com", KeysURL: "https://portal.nousresearch.com"},

	{ID: "openrouter", Name: "OpenRouter", Icon: "openrouter", Kind: KindRelay, Catalog: "openrouter",
		Chat: "https://openrouter.ai/api/v1", Anthropic: "https://openrouter.ai/api",
		// its decision models (liquid/d1, cloudflare/clef, Jev …), listed
		// apart from its chat models, answer System One at /systemone, so
		// a routing group can be classified by one with the same key
		Decide:  "https://openrouter.ai/api/v1",
		Website: "https://openrouter.ai", KeysURL: "https://openrouter.ai/keys",
		// app attribution, for OpenRouter's rankings and analytics
		HeaderHints: []string{"HTTP-Referer", "X-OpenRouter-Title"}},
	// Vercel's AI Gateway (Archie627 on X): one key for every maker's
	// models, as provider/model ids, on OpenAI's chat completions and
	// Responses at /v1 and Anthropic's Messages at the root, each serving
	// every model (vercel.com/docs/ai-gateway/sdks-and-apis); its /v1/models
	// says each row's type (catalog.VercelGateway)
	{ID: "vercel", Name: "Vercel AI Gateway", Icon: "vercel", Kind: KindRelay, Catalog: "vercel",
		Chat: "https://ai-gateway.vercel.sh/v1", Responses: "https://ai-gateway.vercel.sh/v1", Anthropic: "https://ai-gateway.vercel.sh",
		Website: "https://vercel.com/docs/ai-gateway", KeysURL: "https://vercel.com/d?to=%2F%5Bteam%5D%2F%7E%2Fai-gateway%2Fapi-keys"},
	// GMI Cloud (aiandcloud on X): OpenAI-compatible chat completions at
	// api.gmi-serving.com/v1, its model list at /v1/models, the key as Bearer
	// (docs.gmicloud.ai quickstart and LLM API reference). Its docs name no
	// Responses or Messages endpoint, so only Chat is set
	{ID: "gmicloud", Name: "GMI Cloud", Icon: "gmicloud", Kind: KindRelay,
		Chat:    "https://api.gmi-serving.com/v1",
		Website: "https://www.gmicloud.ai", KeysURL: "https://console.gmicloud.ai"},
	{ID: "opencode-go", Name: "OpenCode Go", Icon: "opencode", Kind: KindRelay, Catalog: "opencode-go",
		Chat: "https://opencode.ai/inference/go/openai/v1", Responses: "https://opencode.ai/inference/go/openai/v1", Anthropic: "https://opencode.ai/inference/go/anthropic",
		Note:    "open coding models, $10/month",
		Website: "https://opencode.ai/docs/go", KeysURL: "https://opencode.ai/auth"},
	{ID: "clinepass", Name: "ClinePass", Icon: "cline", Kind: KindRelay,
		Chat:    "https://api.cline.bot/api/v1",
		Note:    "open coding models, $9.99/month",
		Website: "https://docs.cline.bot/getting-started/clinepass", KeysURL: "https://app.cline.bot",
	},
	{ID: "opencode-zen", Name: "OpenCode Zen", Icon: "opencode", Kind: KindRelay, Catalog: "opencode", NoKey: true,
		KeyHint: "optional: free models need no key",
		Chat:    "https://opencode.ai/zen/v1", Responses: "https://opencode.ai/zen/v1", Anthropic: "https://opencode.ai/zen",
		// TypeSafe's Jev (jev-1.13, jev-1.13-free) is no chat model there:
		// Zen serves it on System One at /zen/v1/systemone alone, as its
		// docs' model table says (packages/web/src/content/docs/zen.mdx),
		// so it routes groups like TypeSafe's own (#609's mixed provider)
		Decide:  "https://opencode.ai/zen/v1",
		Website: "https://opencode.ai/docs/zen", KeysURL: "https://opencode.ai/auth"},
	{ID: "kilo", Name: "Kilo Gateway", Icon: "kilo", Kind: KindRelay, NoKey: true,
		Chat:    "https://api.kilo.ai/api/openrouter",
		Note:    "free models with no key",
		KeyHint: "optional: free models need no key",
		Website: "https://kilo.ai/docs/gateway", KeysURL: "https://app.kilo.ai"},
	// Command Code's Provider API: its Claude models on /messages alone, the
	// rest on chat and Responses, as its model list says (#93)
	{ID: "commandcode", Name: "Command Code", Icon: "commandcode", Kind: KindRelay,
		Chat: "https://api.commandcode.ai/provider/v1", Responses: "https://api.commandcode.ai/provider/v1", Anthropic: "https://api.commandcode.ai/provider",
		Website: "https://commandcode.ai/docs/provider", KeysURL: "https://commandcode.ai/settings/keys"},
	{ID: "together", Name: "Together AI", Icon: "together-color", Kind: KindRelay, Catalog: "togetherai",
		Chat:    "https://api.together.xyz/v1",
		Website: "https://api.together.ai", KeysURL: "https://api.together.ai/settings/api-keys"},
	{ID: "fireworks", Name: "Fireworks", Icon: "fireworks-color", Kind: KindRelay, Catalog: "fireworks-ai",
		Chat:    "https://api.fireworks.ai/inference/v1",
		Website: "https://fireworks.ai", KeysURL: "https://app.fireworks.ai/settings/users/api-keys"},
	// Fireworks Nexus (CNSA0422 on X): an account and plan of its own at
	// nexus.fireworks.ai, with keys made there, on the platform's
	// /inference endpoints, which speak chat completions, Responses and
	// messages alike (docs.fireworks.ai/nexus/apis-and-sdks). Pro and Team
	// take only `auto`, Nexus Auto, and refuse an open model named directly
	// with a 403 (nexus/open-models), so `auto` is the list; an Enterprise
	// account's open models are typed in. Nexus Auto reaches Claude and GPT
	// with the user's own keys in the two headers, or with Provider Keys
	// set up on the account.
	{ID: "fireworks-nexus", Name: "Fireworks Nexus", Short: "Nexus", Icon: "fireworks-color", Kind: KindRelay,
		Chat: "https://api.fireworks.ai/inference/v1", Responses: "https://api.fireworks.ai/inference/v1", Anthropic: "https://api.fireworks.ai/inference",
		Note:    "Nexus Auto · Pro, Team, Enterprise",
		Website: "https://docs.fireworks.ai/nexus", KeysURL: "https://nexus.fireworks.ai/settings/api-keys",
		HeaderHints: []string{"x-anthropic-api-key", "x-openai-api-key"}},
	{ID: "siliconflow", Name: "SiliconFlow", Icon: "siliconcloud-color", Kind: KindRelay, Catalog: "siliconflow",
		Chat:    "https://api.siliconflow.cn/v1",
		Website: "https://cloud.siliconflow.cn", KeysURL: "https://cloud.siliconflow.cn/account/ak",
		// the international site is another account, keys and balance (in $)
		Regions: []Region{
			{ID: "cn", Name: "China", Chat: "https://api.siliconflow.cn/v1"},
			{ID: "intl", Name: "Global", Chat: "https://api.siliconflow.com/v1",
				Website: "https://cloud.siliconflow.com", KeysURL: "https://cloud.siliconflow.com/account/ak"},
		}},
	// NVIDIA's hosted NIM endpoints (#197): chat completions only; its
	// /v1/responses answers for a few models alone, 404 for the rest
	{ID: "nvidia", Name: "NVIDIA NIM", Icon: "nvidia-color", Kind: KindRelay, Catalog: "nvidia",
		Chat:    "https://integrate.api.nvidia.com/v1",
		Website: "https://build.nvidia.com", KeysURL: "https://build.nvidia.com/settings/api-keys"},
	// 魔搭's API-Inference (#197), a ModelScope access token as the key; not
	// DashScope, the Qwen presets' API
	{ID: "modelscope", Name: "ModelScope", Icon: "modelscope-color", Kind: KindRelay, Catalog: "modelscope",
		Chat: "https://api-inference.modelscope.cn/v1", Responses: "https://api-inference.modelscope.cn/v1",
		Note:    "魔搭 · API-Inference",
		Website: "https://modelscope.cn/docs/model-service/API-Inference/intro", KeysURL: "https://modelscope.cn/my/myaccesstoken"},
	{ID: "aihubmix", Name: "AiHubMix", Icon: "aihubmix-color", Kind: KindRelay,
		Chat: "https://aihubmix.com/v1", Anthropic: "https://aihubmix.com",
		Website: "https://aihubmix.com", KeysURL: "https://console.aihubmix.com/token"},
	// one key for every vendor's models: Chat on its converter, which
	// takes any of them; GPT on its own Responses API and Claude on its
	// own Messages API, each of which serves its family alone (the
	// model list's type_target says which is which)
	{ID: "pipellm", Name: "PipeLLM", Icon: "pipellm-color", Kind: KindRelay,
		Chat: "https://api.pipellm.ai/openai/v1", Responses: "https://api.pipellm.ai/v1", Anthropic: "https://api.pipellm.ai",
		Website: "https://www.pipellm.ai", KeysURL: "https://console.pipellm.ai"},
	{ID: "302ai", Name: "302.AI", Icon: "ai302-color", Kind: KindRelay,
		Chat: "https://api.302.ai/v1", Anthropic: "https://api.302.ai",
		Website: "https://302.ai", KeysURL: "https://302.ai/api-keys/list"},
	{ID: "cherryin", Name: "CherryIN", Icon: "cherryin-color", Kind: KindRelay,
		Chat: "https://open.cherryin.ai/v1", Responses: "https://open.cherryin.ai/v1", Anthropic: "https://open.cherryin.ai",
		Website: "https://open.cherryin.ai", KeysURL: "https://open.cherryin.ai/console/token"},
	{ID: "yylx", Name: "鱼鱼连线", Icon: "yylx", Kind: KindRelay,
		Chat: "https://app.yylx.io/v1", Anthropic: "https://app.yylx.io",
		Website: "https://yylx.io", KeysURL: "https://app.yylx.io/keys",
		Regions: []Region{
			{ID: "auto", Name: "Auto", Chat: "https://app.yylx.io/v1", Anthropic: "https://app.yylx.io"},
			{ID: "global", Name: "Global", Chat: "https://global.yylx.io/v1", Anthropic: "https://global.yylx.io"},
			{ID: "cn", Name: "China Mainland", Chat: "https://cn.yylx.io/v1", Anthropic: "https://cn.yylx.io"},
		}},
	// a sub2api relay (MindfulReturn on X, 11-14): one root for every
	// protocol, as its docs/api page gives it, Chat and Responses at /v1
	// and Messages at the root; a key serves its group's models alone,
	// which /v1/models lists, and its balance is sub2api's /v1/usage
	// (balance_probe.go). Its site carries the invite AIGoCode sponsors
	// magpie with, as Kimi's do.
	{ID: "aigocode", Name: "AIGoCode", Icon: "aigocode", Kind: KindRelay,
		Chat: "https://api.aigocode.dev/v1", Responses: "https://api.aigocode.dev/v1", Anthropic: "https://api.aigocode.dev",
		Website: "https://www.aigocode.net/invite/MAGPIE?utm_source=magpie&utm_medium=app", KeysURL: "https://www.aigocode.net/dashboard/keys"},

	// Jev answers no conversation: it decides which of a routing group's
	// models takes a turn, and how hard it thinks
	{ID: "typesafe", Name: "TypeSafe Jev", Icon: "typesafe", Kind: KindVendor,
		Decide:  "https://api.typesafe.ai/v1",
		Note:    "routes groups · picks model and effort",
		Website: "https://typesafe.ai", KeysURL: "https://console.typesafe.ai/keys"},
	// Jev as the gateways serve it, to a key made there
	{ID: "vercel-jev", Name: "Jev · Vercel AI Gateway", Icon: "vercel", Kind: KindRelay,
		Decide:  "https://ai-gateway.vercel.sh/typesafe",
		Note:    "routes groups · picks model and effort",
		Website: "https://vercel.com/ai-gateway/models/jev", KeysURL: "https://vercel.com/d?to=%2F%5Bteam%5D%2F%7E%2Fai-gateway%2Fapi-keys"},
	// Workers AI also serves Cloudflare's own decision models, Clef and
	// Clef Flash, on the same key
	{ID: "cloudflare-jev", Name: "Cloudflare Workers AI · Jev, Clef", Icon: "cloudflare-color", Kind: KindRelay,
		Decide:  "https://api.cloudflare.com/client/v4",
		Note:    "routes groups · picks model and effort",
		Website: "https://developers.cloudflare.com/ai/models/typesafe/jev/", KeysURL: "https://dash.cloudflare.com/profile/api-tokens"},
	// Existing Bailian decision providers keep their saved System One URL.
	{ID: "bailian-decision", Name: "Bailian Decision Model", Short: "Bailian Decision", Icon: "bailian-color", Kind: KindVendor,
		Note:    "routes groups · picks model and effort",
		Website: "https://help.aliyun.com/zh/model-studio/decision-model-preview", KeysURL: "https://bailian.console.aliyun.com/?tab=model#/api-key"},
	// the same decision model on the Qwen AI platform's pay as you go
	// (#1506), at maas.qianwenaiapi.com with a key of that platform's
	{ID: "qwen-decision", Name: "Qwen Decision Model", Short: "Qwen Decision", Icon: "qwen-color", Kind: KindVendor,
		Decide:  "https://maas.qianwenaiapi.com/compatible-mode/v1",
		Note:    "routes groups · picks model and effort",
		Website: "https://www.qianwenai.com/models/decision-model-preview", KeysURL: "https://platform.qianwenai.com/home/api-keys"},
	// Volcengine Ark serves System One on its pay-as-you-go API.
	{ID: "volcengine-decision", Name: "Volcengine Ark Decision", Short: "Ark Decision", Icon: "volcengine-color", Kind: KindVendor,
		Decide:  "https://ark.cn-beijing.volces.com/api/v1",
		Note:    "routes groups · picks model and effort",
		Website: "https://www.volcengine.com/product/ark", KeysURL: "https://ark.volcengine.com/region:cn-beijing/apikey"},
	{ID: "ollama", Name: "Ollama", Icon: "ollama", Kind: KindLocal, NoKey: true,
		Chat: "http://localhost:11434/v1", Anthropic: "http://localhost:11434",
		Decide: "http://localhost:11434/v1",
		Note:   "your local models", Website: "https://ollama.com"},
	{ID: "lmstudio", Name: "LM Studio", Icon: "lmstudio", Kind: KindLocal, NoKey: true,
		Chat: "http://localhost:1234/v1",
		Note: "local server, port 1234 by default", Website: "https://lmstudio.ai"},
	{ID: OMLXPreset, Name: "oMLX", Icon: "omlx", Kind: KindLocal, NoKey: true,
		Chat: "http://localhost:8000/v1", Responses: "http://localhost:8000/v1", Anthropic: "http://localhost:8000",
		Decide: "http://localhost:8000/v1",
		Note:   "local server, port 8000 by default", Website: "https://omlx.ai"},
	// GPUStack (github.com/gpustack/gpustack), a self-hosted model server:
	// its OpenAI-compatible API is at <server>/v1 (/v1-openai is the legacy
	// path), a Bearer API key from its UI, and GET /v1/models lists the
	// ready models the key may use. The server is the user's own: port 80 by
	// default, on this machine or another.
	{ID: GPUStackPreset, Name: "GPUStack", Icon: "gpustack", Kind: KindLocal,
		Chat: "http://localhost/v1",
		Note: "your own server and API key", Website: "https://github.com/gpustack/gpustack"},
	{ID: MLXServePreset, Name: "MLX-Serve", Icon: "mlx-serve", Kind: KindLocal, NoKey: true,
		Chat: "http://localhost:11234/v1", Responses: "http://localhost:11234/v1", Anthropic: "http://localhost:11234",
		Decide: "http://localhost:11234/v1",
		Note:   "local server, port 11234 by default", Website: "https://github.com/ddalcu/mlx-serve"},

	// another computer's magpie, shared on its network (remote_magpie.go):
	// its providers, routing groups and usage stay there, each request
	// goes on in the API the agent spoke
	{ID: RemoteMagpiePreset, Name: "Remote magpie", Icon: "magpie", Kind: KindRemote,
		Note:           "another computer's magpie, shared on its network",
		Endpoint:       "http://192.168.1.20:3425",
		EndpointHint:   "The address and API key the other computer's magpie shows in Settings › Network and sharing, under Share on local network. Its models and routing groups are listed here; each request goes on in the API the agent spoke.",
		EndpointNeeded: "The other magpie's address is needed"},

	// Display metadata for saved configurations.
	{ID: "google-vertex", Name: "Google Vertex AI", Icon: "vertexai-color", Kind: KindVendor},
	{ID: "bedrock", Name: "Amazon Bedrock", Icon: "bedrock-color", Kind: KindVendor},
	{ID: "bedrock-mantle", Name: "Amazon Bedrock (Mantle)", Icon: "bedrock-color", Kind: KindVendor},
}

// qwenCloudRegions are Qwen Cloud's pay-as-you-go regions, each at its own
// host and named by its id, as Alibaba's docs name them.
func qwenCloudRegions(ids ...string) []Region {
	out := make([]Region, len(ids))
	for i, id := range ids {
		out[i] = Region{ID: id, Name: id, Chat: qwenCloudChat(id), Anthropic: qwenCloudAnthropic(id)}
	}
	return out
}

func qwenCloudChat(region string) string {
	return "https://" + region + ".maas.qwencloudapi.com/compatible-mode/v1"
}

func qwenCloudAnthropic(region string) string {
	return "https://" + region + ".maas.qwencloudapi.com/apps/anthropic"
}

// AddablePresets lists the presets offered when adding a provider.
func AddablePresets() []PresetDef {
	return []PresetDef{*builtinPreset(RemoteMagpiePreset)}
}

// FromAddablePreset builds a provider from a preset offered for new providers.
func FromAddablePreset(id string) (Provider, error) {
	if id != RemoteMagpiePreset {
		return Provider{}, errorf("preset %q is unavailable for new providers. Use a base URL to add a custom provider", id)
	}
	return FromPreset(id)
}

// presetAliases are ids presets carried before, each the preset since and
// the region it is (none: the preset's default): qianfan's first day's
// (qianfan-token-plan, v0.1.394), and Tencent Cloud's three presets, its
// Token Plan and TokenHub's China and global pay as you go, made one.
var presetAliases = map[string]struct{ preset, region string }{
	"qianfan-token-plan":  {"baidu-qianfan", ""},
	"tencent-token-plan":  {"tencent-cloud", "plan"},
	"tencent-tokenhub-cn": {"tencent-cloud", "cn"},
	"tencent-tokenhub":    {"tencent-cloud", "intl"},
}

// regionAliases are region ids a preset's keys may name from before its
// regions were made one: Tencent Cloud's 企业版 in China is its plan.
var regionAliases = map[string]map[string]string{
	"tencent-cloud": {"enterprise": "plan"},
}

// RegionID is the region a preset's region id names now: an id from
// before regions were made one (a key's plan, an import link, region= on
// the command line) is the region it became.
func RegionID(preset, id string) string {
	if a, ok := regionAliases[preset][strings.ToLower(id)]; ok {
		return a
	}
	return id
}

// Preset finds a preset by id, or by an id it carried before
// (presetAliases), or a partner listed now or before (partners.go).
func Preset(id string) *PresetDef {
	if pr := builtinPreset(id); pr != nil {
		return pr
	}
	return partnerPreset(id)
}

// builtinPreset is the preset of that id built into magpie, partners'
// aside.
func builtinPreset(id string) *PresetDef {
	if a, ok := presetAliases[id]; ok {
		id = a.preset
	}
	for i := range presets {
		if presets[i].ID == id {
			return &presets[i]
		}
	}
	return nil
}

// FromPreset builds a provider from a preset; the caller adds the key. An
// id the preset carried before builds it at the region that id was.
func FromPreset(id string) (Provider, error) {
	pr := Preset(id)
	if pr == nil {
		return Provider{}, errorf("no preset %q — magpie presets lists them", id)
	}
	p := Provider{
		ID: pr.ID, Name: pr.Name, Icon: pr.Icon, Preset: pr.ID,
		Chat: pr.Chat, Responses: pr.Responses, Anthropic: pr.Anthropic, Decide: pr.Decide,
		Catalog: pr.Catalog, Website: pr.Website, KeysURL: pr.KeysURL,
	}
	if a, ok := presetAliases[id]; ok && a.region != "" {
		for _, r := range pr.Regions {
			if r.ID == a.region {
				p.atRegionOf(pr, r)
			}
		}
	}
	return p, nil
}

// atRegionOf puts the provider at a region of its preset pr: its
// endpoints, and its key page, docs and catalog where it has its own.
func (p *Provider) atRegionOf(pr *PresetDef, r Region) {
	p.Chat, p.Responses, p.Anthropic, p.Decide = r.Chat, r.Responses, r.Anthropic, cmp.Or(r.Decide, pr.Decide)
	p.KeysURL = cmp.Or(r.KeysURL, p.KeysURL)
	p.Website = cmp.Or(r.Website, p.Website)
	p.Catalog = cmp.Or(r.Catalog, pr.Catalog)
}

// IconForCatalog names the logo of the vendor behind a models.dev
// provider id, or "" when no preset covers it. A preset names several
// catalogs ("stepfun-ai-step-plan, stepfun-ai"), so an id is also found in
// that list; a preset whose catalog is exactly the id comes first, so
// A shared catalog never gives another maker's models the wrong logo.
func IconForCatalog(catalogID string) string {
	if catalogID == "" {
		return ""
	}
	for _, p := range presets {
		if p.Catalog == catalogID || slices.ContainsFunc(p.Regions, func(r Region) bool { return r.Catalog == catalogID }) {
			return p.Icon
		}
	}
	for _, p := range presets {
		if slices.Contains(Provider{Catalog: p.Catalog}.Catalogs(), catalogID) ||
			slices.ContainsFunc(p.Regions, func(r Region) bool { return slices.Contains(Provider{Catalog: r.Catalog}.Catalogs(), catalogID) }) {
			return p.Icon
		}
	}
	return ""
}
