package tui

import (
	"testing"

	"github.com/lovephilo/mini-magpie/internal/provider"
)

// A local server from an older configuration keeps its protocol paths when
// the address is edited. The add picker offers user-supplied URLs instead.
func TestTUIEditsASavedLocalPresetAtItsAddress(t *testing.T) {
	home(t)
	stored, err := provider.FromPreset("omlx")
	if err != nil {
		t.Fatal(err)
	}
	if err := stored.AtAddress("http://127.0.0.1:1"); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(stored); err != nil {
		t.Fatal(err)
	}
	at := func(m model, id string) model {
		m.reloadProviders()
		for i, p := range m.provs {
			if p.ID == id {
				m.prow = i
			}
		}
		return m
	}
	m := press(t, model{w: 120, h: 40}, "2")
	p, err := provider.Find("omlx")
	if err != nil {
		t.Fatal(err)
	}

	// w: the address now, and changed
	m = at(m, "omlx")
	m = press(t, m, "w")
	if m.mode != modeAsk || m.ask.input.Value() != "http://127.0.0.1:1" {
		t.Fatalf("w opened %q (mode %v), not the address now", m.ask.input.Value(), m.mode)
	}
	m = press(t, m, "ctrl+u")
	m = typeIn(m, "127.0.0.1:2")
	m = press(t, m, "enter")
	wantFlash(t, m, true, "address http://127.0.0.1:2")
	p, _ = provider.Find("omlx")
	if p.Chat != "http://127.0.0.1:2/v1" || p.Responses != "http://127.0.0.1:2/v1" || p.Anthropic != "http://127.0.0.1:2" {
		t.Fatalf("after w: %q %q %q", p.Chat, p.Responses, p.Anthropic)
	}
	// a refused one leaves it
	m = press(t, m, "w", "ctrl+u")
	m = typeIn(m, "no such thing")
	m = press(t, m, "enter")
	wantFlash(t, m, false, "is not an address like")
	if p, _ := provider.Find("omlx"); p.Chat != "http://127.0.0.1:2/v1" {
		t.Fatalf("a refused w left %q", p.Chat)
	}

	// URLs set apart stay when the address is left as it opened, or typed
	// again in another form
	p, _ = provider.Find("omlx")
	p.Chat, p.Responses, p.Anthropic = "http://10.0.0.2:8000/v1", "http://10.0.0.2:8000/v1", "http://10.0.0.3:9000"
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	for _, typed := range []string{"", "10.0.0.2:8000/v1"} {
		m = at(m, "omlx")
		m = press(t, m, "w")
		if typed != "" {
			m = press(t, m, "ctrl+u")
			m = typeIn(m, typed)
		}
		m = press(t, m, "enter")
		wantFlash(t, m, true, "address unchanged")
		if p, _ := provider.Find("omlx"); p.Chat != "http://10.0.0.2:8000/v1" || p.Anthropic != "http://10.0.0.3:9000" {
			t.Fatalf("w, %q, enter moved them: %q %q", typed, p.Chat, p.Anthropic)
		}
	}
}
