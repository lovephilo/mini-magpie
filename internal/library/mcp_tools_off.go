package library

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// cleanTools is a list of tool names as kept: trimmed, each once, in
// order, none empty, none with a line break, none too long to be a name.
func cleanTools(names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || slices.Contains(out, n) {
			continue
		}
		if strings.ContainsAny(n, "\r\n\x00") || utf8.RuneCountInString(n) > maxToolName {
			return nil, fmt.Errorf("%q isn't a tool's name", n)
		}
		out = append(out, n)
	}
	slices.Sort(out)
	return out, nil
}

// ServerTools sets the tools of a server its agents leave out (nf1qaz2w on
// Discord); none turns every tool on again.
func ServerTools(name string, off []string) (*Result, error) {
	off, err := cleanTools(off)
	if err != nil {
		return nil, err
	}
	return change(func(l *Library) error {
		s := l.server(name)
		if s == nil {
			return fmt.Errorf("no server called %s", name)
		}
		s.DisabledTools = off
		return nil
	})
}
