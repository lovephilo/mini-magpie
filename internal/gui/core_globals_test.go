package gui

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestCoreWindowGlobals enforces that embedded frontend scripts do not leak
// private cross-module globals directly onto window or self. Internal core
// and lazy-module exports belong on window.magpieCore, keeping the global
// window surface restricted to the frozen public window.magpie plugin SDK,
// boot/polyfill hooks, and Go ExecJS bridges.
func TestCoreWindowGlobals(t *testing.T) {
	allowed := map[string]bool{
		// Public plugin SDK (kernel.js, frozen contract)
		"magpie": true,
		// Internal core namespace (theme.js)
		"magpieCore": true,
		// Server boot injection and Safari 15.0 polyfill
		"bootPrefs":       true,
		"structuredClone": true,
		// Native host Go ExecJS hooks
		"magpieWindowVisibility": true,
		"magpiePanelOpenAt":      true,
		"magpieCaption":          true,
		"magpieMaximised":        true,
		"hideAccounts":           true,
		"askQuit":                true,
		"receiveFonts":           true,
	}

	assignRe := regexp.MustCompile(`\b(?:window|self)\.([A-Za-z0-9_$]+)\s*=[^=]`)
	var bad []string
	err := fs.WalkDir(staticFS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".js" {
			return err
		}
		if p == "i18n.js" || strings.HasSuffix(p, ".i18n.js") || strings.HasSuffix(p, "/i18n.js") {
			return nil
		}
		b, err := fs.ReadFile(staticFS(), p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "//") || strings.HasPrefix(trim, "*") {
				continue
			}
			for _, m := range assignRe.FindAllStringSubmatch(line, -1) {
				if !allowed[m[1]] {
					bad = append(bad, p+":"+strconv.Itoa(i+1)+" assigns window/self."+m[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) > 0 {
		t.Errorf("private globals assigned directly on window/self (move to magpieCore):\n%s", strings.Join(bad, "\n"))
	}
}
