package provider

import "testing"

// An import link can name a provider that shares a subscription's name.
func TestImportLinkNamedAsSubscription(t *testing.T) {
	claudeHome(t)
	for _, link := range []string{
		"magpie://import?name=Codex&anthropic=https://relay-1487.example.com&key=sk-x",
		"magpie://import?name=Relay&id=chatgpt-api&anthropic=https://relay-1487.example.com&key=sk-x",
	} {
		p, err := ParseImport(link)
		if err != nil {
			t.Fatal(err)
		}
		if subscriptionID(p.ID) {
			t.Errorf("%s: id %q is a subscription's", link, p.ID)
		}
	}
}
