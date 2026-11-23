package agent

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/access"
	"github.com/lovephilo/mini-magpie/internal/gateway"
)

// Agent configurations use the sharing key at a LAN address and
// the local gateway token on loopback.
func TestGatewayKeyBeyondLoopback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	remote := "http://172.23.80.1:3425"
	local := "http://127.0.0.1:3425"

	keys := func(gw string) map[string]string {
		oc := magpieProviderJSONAt("opencode", "opencode", gw).(map[string]any)["options"].(map[string]any)
		pi := magpieProviderJSONAt("pi", "pi", gw).(map[string]any)
		out := map[string]string{
			"opencode": oc["apiKey"].(string),
			"pi":       pi["apiKey"].(string),
		}
		return out
	}
	want := func(gw, key string) {
		t.Helper()
		for agent, k := range keys(gw) {
			if k != key {
				t.Errorf("%s at %s: key %q, want %q", agent, gw, k, key)
			}
		}
	}

	want(remote, gateway.Token) // nothing shared: nothing else to give
	if err := access.ConfigureLAN(true, false); err != nil {
		t.Fatal(err)
	}
	lan := access.LANSecret()
	if !strings.HasPrefix(lan, access.Prefix) {
		t.Fatalf("LAN key %q", lan)
	}
	want(remote, lan)
	want(local, gateway.Token)
	want("http://localhost:3425", gateway.Token)
	if !ourKey(lan) || !ourKey(gateway.Token) || ourKey("sk-someone-else") || ourKey("") {
		t.Error("ourKey tells magpie's keys from others wrongly")
	}

	if err := access.ConfigureLAN(false, false); err != nil {
		t.Fatal(err)
	}
	want(remote, gateway.Token)
}

// Pi's configuration uses the sharing key on a pinned LAN address.
func TestPinnedGatewayKeyForPi(t *testing.T) {
	_ = syncHome(t)
	t.Setenv("MAGPIE_ADDR", "172.23.80.1:3425")
	gw := gateway.URL()
	if gw != "http://172.23.80.1:3425" {
		t.Fatalf("gateway URL %q", gw)
	}
	key := func() string {
		return magpieProviderJSONAt("pi", "pi", gw).(map[string]any)["apiKey"].(string)
	}
	if got := key(); !strings.HasPrefix(got, gateway.Token) {
		t.Fatalf("before sharing: Pi key %q", got)
	}
	if err := access.ConfigureLAN(true, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { access.ConfigureLAN(false, false) })
	if got, want := key(), access.LANSecret(); got != want || !strings.HasPrefix(want, access.Prefix) {
		t.Fatalf("with sharing: Pi key %q, want %q", got, want)
	}
}
