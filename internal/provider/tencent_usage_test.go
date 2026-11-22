package provider

import "testing"

// A custom provider at the Token Plan's address is the user's own (ysm119):
// its key goes as a Bearer token on Chat and Responses.
func TestCustomTokenHubIsSentAsTyped(t *testing.T) {
	p := Provider{ID: "mine", Chat: "https://tokenhub.tencentmaas.com/plan/v3", Key: "sk-tFAKEueJF"}
	for _, proto := range []Protocol{Chat, Responses} {
		if h := AuthHeaders(p, proto); len(h) != 1 || h["Authorization"] != "Bearer sk-tFAKEueJF" {
			t.Errorf("%s: %v", proto, h)
		}
	}
}
