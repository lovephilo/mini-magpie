package provider

import "testing"

func TestSqlitePath(t *testing.T) {
	for in, want := range map[string]string{
		`C:/Users/me/data/state.db`: "/C:/Users/me/data/state.db",
		"/Users/me/data/state.db":   "/Users/me/data/state.db",
	} {
		if got := sqlitePath(in); got != want {
			t.Errorf("sqlitePath(%q) = %q, want %q", in, got, want)
		}
	}
}
