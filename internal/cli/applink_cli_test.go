package cli

import (
	"strings"
	"testing"
)

func TestUnregisteredDesktopAgentDoesNotOpenAnything(t *testing.T) {
	groupsHome(t)
	oldOpen, oldLink := openInBrowser, appLink
	t.Cleanup(func() { openInBrowser, appLink = oldOpen, oldLink })
	openInBrowser = func(u string) { t.Errorf("opened %s", u) }
	appLink = func(u string, _ func(string) error) error {
		t.Errorf("handed over %s", u)
		return nil
	}
	for _, id := range []string{"cindy", "aionui", "cherrystudio"} {
		if err := run([]string{id, "add"}); err == nil || !strings.Contains(err.Error(), "unknown agent") {
			t.Errorf("%s add: %v", id, err)
		}
	}
}
