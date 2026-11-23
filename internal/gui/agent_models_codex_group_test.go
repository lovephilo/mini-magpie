package gui

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/agent"
	"github.com/lovephilo/mini-magpie/internal/catalog"
	"github.com/lovephilo/mini-magpie/internal/provider"
)

// codexSignedInSandbox signs a ChatGPT account in to a sandbox Codex, with
// the models its backend lists, and returns their ids.
func codexSignedInSandbox(t *testing.T) []string {
	t.Helper()
	home := sandboxHome(t)
	codexHome := filepath.Join(home, ".codex")
	t.Setenv("CODEX_HOME", codexHome)
	os.MkdirAll(codexHome, 0o700)
	jwt := func(c any) string {
		b, _ := json.Marshal(c)
		return "e30." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
	}
	auth, _ := json.Marshal(map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{
		"id_token":     jwt(map[string]any{"email": "a@x.y", "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "plus", "chatgpt_account_id": "acc"}}),
		"access_token": jwt(map[string]any{"exp": time.Now().Add(24 * time.Hour).Unix()}), "refresh_token": "r", "account_id": "acc"}})
	os.WriteFile(filepath.Join(codexHome, "auth.json"), auth, 0o600)
	os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte("model = \"gpt-5.5\"\n"), 0o600)
	ids := []string{"gpt-5.5", "gpt-5.4", "gpt-5.4-mini", "gpt-5.3-codex", "gpt-5.2"}
	var cache []map[string]any
	var live []catalog.Model
	for i, id := range ids {
		cache = append(cache, map[string]any{"slug": id, "display_name": id, "visibility": "list", "priority": i, "context_window": 400000})
		live = append(live, catalog.Model{ID: id, Context: 400000})
	}
	b, _ := json.Marshal(map[string]any{"etag": "x", "models": cache})
	os.WriteFile(filepath.Join(codexHome, "models_cache.json"), b, 0o600)
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := catalog.SaveLive("codex", provider.CodexBase, live); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestCodexNamedPluginModelListUsesGatewayRefs(t *testing.T) {
	codexSignedInSandbox(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	installAgentFixture(t, `
export const agent = { id: "codex", name: "Fixture Agent", config: "~/.fixture-agent.json", model: "model", prefix: "magpie/" };
export function connect({ gateway }) { return { baseURL: gateway.v1 }; }
`)
	writeAgentTestFile(t, filepath.Join(home, ".fixture-agent.json"), `{"model":"gpt-5.5"}`)
	mux := http.NewServeMux()
	agentModelsAPI(mux)
	var list struct{ Models []agentModelJSON }
	getJSON(t, mux, "/api/agent-models/codex", &list)
	for _, m := range list.Models {
		if m.ID != "codex/gpt-5.5" {
			continue
		}
		if m.Own || m.InUse {
			t.Fatalf("ChatGPT model marked as the plugin's own active model: %+v", m)
		}
		return
	}
	t.Fatalf("ChatGPT model missing from the list: %+v", list.Models)
}

// ChatGPT models hidden behind a routing group leave the gateway and both
// kinds of Agent model lists. Showing the members again puts them beside
// the group in those lists.
func TestGroupAloneKeepsSubscriptionModelsOutOfEveryAgentsList(t *testing.T) {
	ids := codexSignedInSandbox(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	testModelAgent(t, home)
	var refs []string
	for _, id := range ids {
		refs = append(refs, "codex/"+id)
	}
	listed := func(a *agent.Agent) map[string]bool {
		out := map[string]bool{}
		for _, m := range agentModelList(a) {
			out[m.ID] = true
		}
		return out
	}
	picks := func(a *agent.Agent) []string {
		var out []string
		for _, f := range agentFields(a, a.Values()) {
			if f.Key != "model" {
				continue
			}
			for _, o := range f.Options {
				out = append(out, o.Value)
			}
		}
		return out
	}
	// a picker's value is the ref, or the ref after a prefix of the agent's
	member := func(v string) bool {
		return slices.ContainsFunc(refs, func(r string) bool { return v == r || strings.HasSuffix(v, "/"+r) })
	}
	// the group names every one of them
	g := provider.Group{ID: "mygpt", Name: "MyGPT", Members: refs, Unlists: true}
	if err := provider.SaveGroup(g); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"pi", "fixture"} {
		a, err := agent.Find(id)
		if err != nil {
			t.Fatal(err)
		}
		got := listed(a)
		if !got["group/mygpt"] {
			t.Fatalf("%s's list doesn't show group/mygpt: %v", id, got)
		}
		for _, ref := range refs {
			if got[ref] {
				t.Errorf("the group alone: %s in %s's list", ref, a.ID)
			}
		}
		if shown, _ := provider.CatalogFor(a.ListsFor()); slices.ContainsFunc(shown, func(e provider.Entry) bool { return slices.Contains(refs, e.ID) }) {
			t.Errorf("the group alone: a member in what %s is written and /v1/models gives it", a.ID)
		}
		if p := picks(a); slices.ContainsFunc(p, member) {
			t.Errorf("the group alone: %s's picker offers a member: %v", a.ID, p)
		}
	}
	for _, e := range provider.Catalog() {
		if slices.Contains(refs, e.ID) {
			t.Errorf("the gateway's /v1/models for a client lists %s, kept for the group", e.ID)
		}
	}
	// the picker's "kept for routing groups" note names them
	for _, ref := range refs {
		if !slices.ContainsFunc(unlistedModels(), func(m unlistedJSON) bool { return m.ID == ref }) {
			t.Errorf("%s not said kept for routing groups", ref)
		}
	}

	// its models too: every agent lists them beside the group
	g.Unlists = false
	if err := provider.SaveGroup(g); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"pi", "fixture"} {
		a, err := agent.Find(id)
		if err != nil {
			t.Fatal(err)
		}
		got := listed(a)
		for _, ref := range refs {
			if !got[ref] || !got["group/mygpt"] {
				t.Errorf("its models too: %s's list %v lacks %s or the group", id, got, ref)
			}
		}
	}
}
