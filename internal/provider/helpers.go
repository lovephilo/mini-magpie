package provider

import (
	"os"
	"strings"

	"github.com/lovephilo/mini-magpie/internal/edit"
	"github.com/lovephilo/mini-magpie/internal/lazyre"
	"github.com/lovephilo/mini-magpie/internal/plugin"
)

var (
	ansi           = lazyre.New(`\x1b\[[0-9;?]*[A-Za-z]`)
	addPlugin      = plugin.Add
	addPluginExact = plugin.AddExact
)

func writeFileAtomic(path string, b []byte) error {
	path, err := edit.Target(path)
	if err != nil {
		return err
	}
	return writeChanged(path, b, 0o600)
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
