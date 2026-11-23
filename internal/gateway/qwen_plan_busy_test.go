package gateway

import (
	"net/http/httptest"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// The Qwen Token Plan's words for the 429 it answers under many requests
// at once, its quota far from used, as the reporter quoted them
// (pelikanade on X: "HTTP 429: Qwen Token Plan: Allocated quota exceeded,
// please increase your quota limit"; "Qwen Token Plan: " is magpie's
// label), in OpenAI's error shape on /compatible-mode/v1 and DashScope's
// own.
var qwenPlanBusyBodies = []string{
	`{"error":{"message":"Allocated quota exceeded, please increase your quota limit","type":"limit_requests","param":null,"code":"limit_requests"},"request_id":"x"}`,
	`{"code":"Throttling.AllocationQuota","message":"Allocated quota exceeded, please increase your quota limit.","request_id":"x"}`,
}

// scriptedAs is scriptedOn for a provider of the preset given, named
// name.
func scriptedAs(t *testing.T, id, name, preset string, s *scripted) {
	t.Helper()
	up := httptest.NewServer(s)
	t.Cleanup(up.Close)
	p := provider.Provider{ID: id, Name: name, Preset: preset, Key: "k", Models: []string{"m"}, Chat: up.URL + "/compatible-mode/v1"}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
}

// qwenStreamOK is a whole reply streamed: magpie asks DashScope's Token
// Plan for one streamed (TestDashScopeWholeAskedStreamed).
const qwenStreamOK = "data: {\"id\":\"ok\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"hello\"},\"finish_reason\":null}]}\n\n" +
	"data: {\"id\":\"ok\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"

func qwenBusyTimes(n int, body string) *scripted {
	a := &scripted{}
	for range n {
		a.replies = append(a.replies, reply{429, "", body})
	}
	a.replies = append(a.replies, reply{200, "text/event-stream", qwenStreamOK})
	return a
}

// Another vendor's 429 in the same words is as it was: DashScope's
// pay-as-you-go limit per minute, Bailian's Token Plan, a relay that
// isn't Alibaba's. None is asked again in place; the plain provider's
// agent has the 429 at once, a group's next member is asked at once.
func TestOtherVendorsAllocatedQuotaUnchanged(t *testing.T) {
	said := qwenPlanBusyBodies[0]
	for _, x := range []struct{ name, preset string }{
		{"Qwen (China)", "qwen-cn"},
		{"Bailian Token Plan", "bailian-token-plan"},
		{"Relay", ""},
	} {
		fresh(t)
		a := qwenBusyTimes(2, said)
		scriptedAs(t, "a", x.name, x.preset, a)
		if code, body := postAs(t, New(), "", `{"model":"a/m","messages":[{"role":"user","content":"hi"}]}`); code != 429 || a.n != 1 {
			t.Errorf("%s alone: %d after %d tries: %s", x.name, code, a.n, body)
		}

		fresh(t)
		a = qwenBusyTimes(2, said)
		b := &scripted{replies: []reply{{200, "", chatOK}}}
		scriptedAs(t, "a", x.name, x.preset, a)
		scriptedOn(t, "b", provider.Chat, b)
		if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"a/m", "b/m"}, Routing: provider.Ordered}); err != nil {
			t.Fatal(err)
		}
		if code, body := postAs(t, New(), "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`); code != 200 || a.n != 1 || b.n != 1 {
			t.Errorf("%s in a group: %d (a %d, b %d): %s", x.name, code, a.n, b.n, body)
		}
	}
}
