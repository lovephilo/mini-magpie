package provider

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"

	_ "github.com/lovephilo/mini-magpie/internal/sqlitedb"
)

// OpenReadOnly opens a SQLite database without writing to it and waits for active writes.
func OpenReadOnly(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: sqlitePath(path), RawQuery: "mode=ro&_pragma=busy_timeout(3000)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("can't open %s: %w", path, err)
	}
	return db, nil
}

// sqlitePath adds the slash a SQLite file URI needs before a Windows drive.
func sqlitePath(path string) string {
	p := filepath.ToSlash(path)
	if len(p) >= 2 && p[1] == ':' {
		p = "/" + p
	}
	return p
}
