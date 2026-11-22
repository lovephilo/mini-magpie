package agent

import (
	"testing"
)

// An agent that spells a model provider/model, magpie's as magpie/<ref>:
// one of its own providers named as one of magpie's (its own relay, and
// magpie's relay) is its own model, not magpie's. The row isn't connected
// on it, and Disconnect from magpie puts it back and is done, rather than
// leaving the row connected on the model it went back to (#835, OpenHanako's
// own deepseek/deepseek-v4-pro).
func TestOwnProviderNamedAsMagpies(t *testing.T) {
	for _, id := range []string{"pi", "aider"} {
		t.Run(id, func(t *testing.T) {
			pluggedHome(t, aiderSrc)
			a := mustFind(t, id)
			f := a.Field("model")
			const own = "deepseek/pro"
			if err := f.Set(own); err != nil {
				t.Fatal(err)
			}
			if got := f.Get(); got != own || a.Wired() {
				t.Fatalf("private model: %q, wired=%v", got, a.Wired())
			}
			if err := a.Connect(); err != nil || !a.Wired() {
				t.Fatalf("connect: wired=%v, err=%v", a.Wired(), err)
			}
			if err := a.Disconnect(); err != nil {
				t.Fatal(err)
			}
			if got := f.Get(); got != own || a.Wired() {
				t.Errorf("after disconnect: %q, wired=%v", got, a.Wired())
			}
		})
	}
}
