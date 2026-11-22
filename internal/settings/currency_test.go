package settings

import (
	"bytes"
	"os"
	"testing"
)

func TestLegacyDisplayCurrency(t *testing.T) {
	for _, c := range []struct {
		name, file, currency, tray string
	}{
		{"legacy CNY", `{"currency":"provider","totalCurrency":"cny"}`, "cny", "cny"},
		{"legacy USD", `{"currency":"provider","totalCurrency":"usd","trayCurrency":"cny"}`, "usd", "cny"},
		{"legacy default", `{"currency":"provider"}`, "usd", "usd"},
		{"explicit USD", `{"currency":"usd","totalCurrency":"cny"}`, "usd", "usd"},
		{"explicit CNY", `{"currency":"cny","totalCurrency":"usd"}`, "cny", "cny"},
		{"currency absent", `{"totalCurrency":"cny"}`, "usd", "usd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dockHome(t)
			if err := os.WriteFile(Path(), []byte(c.file), 0o600); err != nil {
				t.Fatal(err)
			}
			s, err := LoadChecked()
			if err != nil {
				t.Fatal(err)
			}
			if s.Currency != c.currency || s.TotalCostIn() != c.currency || s.TrayCostIn() != c.tray {
				t.Fatalf("currency %q, cost %q, tray %q; want %q, %q, %q", s.Currency, s.TotalCostIn(), s.TrayCostIn(), c.currency, c.currency, c.tray)
			}
			if err := Save(s); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(Path())
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(b, []byte(`"totalCurrency"`)) || Load().Currency != c.currency {
				t.Fatalf("saved currency was not migrated: %s", b)
			}
		})
	}
}

func TestTrayCostIn(t *testing.T) {
	dockHome(t)
	for _, c := range []struct {
		s    Settings
		want string
	}{
		{Settings{}, "usd"},
		{Settings{Currency: "cny"}, "cny"},
		{Settings{Currency: "cny", TrayCurrency: "usd"}, "usd"},
		{Settings{Currency: "usd", TrayCurrency: "cny"}, "cny"},
	} {
		if got := c.s.TrayCostIn(); got != c.want {
			t.Errorf("currency %q, menu bar %q: TrayCostIn() = %s, want %s", c.s.Currency, c.s.TrayCurrency, got, c.want)
		}
	}
	if Save(Settings{TrayCurrency: "eur"}) == nil {
		t.Fatal("bad menu bar currency accepted")
	}
	if Save(Settings{TrayCurrency: "provider"}) == nil {
		t.Fatal("per-provider menu bar currency accepted")
	}
	from := Settings{TrayCurrency: "usd"}
	from.KeepOwn(Settings{TrayCurrency: "cny"})
	if from.TrayCurrency != "cny" {
		t.Fatalf("a synced file's menu bar currency replaced this computer's: %q", from.TrayCurrency)
	}
}
