package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lovephilo/mini-magpie/internal/fx"
	"github.com/lovephilo/mini-magpie/internal/settings"
)

func TestFXAndTrayCurrency(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	fx.Reset()
	cache := fx.CachePath()
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(fx.Rate{CNYPerUSD: 7.25, At: time.Now().Add(-time.Hour)})
	if err := os.WriteFile(cache, b, 0o644); err != nil {
		t.Fatal(err)
	}
	fx.Reset()
	if err := settings.Save(settings.Settings{Currency: "cny"}); err != nil {
		t.Fatal(err)
	}
	for _, got := range []fxJSON{state().FX, settingsState().FX} {
		if got.Rate != 7.25 || got.At == nil || got.Stale {
			t.Fatalf("FX = %+v, want a fresh rate of 7.25", got)
		}
	}
	if c, rate := trayCurrency(); c != "cny" || rate != 7.25 {
		t.Fatalf("menu bar follows CNY display currency, got %s at %v", c, rate)
	}
	if err := settings.Save(settings.Settings{Currency: "cny", TrayCurrency: "usd"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := trayCurrency(); c != "usd" {
		t.Fatalf("menu bar set to usd, totals in cny: menu bar in %s", c)
	}
	if c, rate := totalsCurrency(); c != "cny" || rate != 7.25 {
		t.Fatalf("menu bar set to usd, totals in cny: totals in %s at %v", c, rate)
	}
	if err := settings.Save(settings.Settings{Currency: "usd", TrayCurrency: "cny"}); err != nil {
		t.Fatal(err)
	}
	if c, rate := trayCurrency(); c != "cny" || rate != 7.25 {
		t.Fatalf("menu bar set to cny, totals in usd: menu bar in %s at %v", c, rate)
	}
}
