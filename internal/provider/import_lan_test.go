package provider

import (
	"path/filepath"
	"testing"
)

func TestKeylessRelayOnOwnNetwork(t *testing.T) {
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))

	for _, base := range []string{"http://192.168.1.10:8080/v1", "http://10.0.0.5:8080/v1", "http://172.16.3.4:8080/v1", "http://100.101.102.103:8080/v1", "http://gpu.local:8080/v1", "http://[fd00::5]:8080/v1"} {
		p := Provider{ID: "lan-relay", Name: "LAN relay", Responses: base}
		if err := Save(p); err != nil {
			t.Errorf("%s: %v", base, err)
		} else if q, _ := Find("lan-relay"); !q.Ready() {
			t.Errorf("%s: saved but not ready", base)
		}
	}
	for _, base := range []string{"https://relay.example.com/v1", "http://8.8.8.8:8080/v1"} {
		if err := Save(Provider{ID: "far-relay", Name: "Far relay", Responses: base}); err == nil {
			t.Errorf("%s saved with no key", base)
		}
	}
}
