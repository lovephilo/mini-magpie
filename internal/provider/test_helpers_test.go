package provider

import (
	"runtime"
	"testing"

	"github.com/lovephilo/mini-magpie/internal/plugin"
)

func FromPresetKey(t *testing.T, id, key string) Provider {
	t.Helper()
	p, err := FromPreset(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Key = key
	return p
}

func shellFakes(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
}

func saveLogins(t *testing.T, ls ...savedLogin) {
	t.Helper()
	loginsMu.Lock()
	defer loginsMu.Unlock()
	if err := writeLogins(ls); err != nil {
		t.Fatal(err)
	}
}

func mustPlugin(t *testing.T) plugin.Provider {
	t.Helper()
	for _, p := range plugin.Cached() {
		if p.ID == "fakeco" {
			return p
		}
	}
	t.Fatal("no fakeco plugin provider")
	return plugin.Provider{}
}

func loginOf(t *testing.T, ls []savedLogin, agent, user string) savedLogin {
	t.Helper()
	for _, l := range ls {
		if l.Agent == agent && l.User == user {
			return l
		}
	}
	t.Fatalf("no %s login for %q in %+v", agent, user, ls)
	return savedLogin{}
}
