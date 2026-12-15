package store

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// OpenReadOnly opens a plain (not password-protected) database for reading only.
// It changes nothing about the file: no schema updates, no journal mode change,
// and any attempt to write is refused. It is for looking at a database without
// switching to it. A protected database returns ErrPasswordRequired.
func OpenReadOnly(path string) (*Store, error) {
	if enc, err := IsEncrypted(path); err != nil {
		return nil, err
	} else if enc {
		return nil, ErrPasswordRequired
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // a Windows drive path such as C:/data needs file:///C:/data
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}

	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// One connection, so the read-only setting below applies to every query
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA query_only = ON;"); err != nil {
		db.Close()
		return nil, err
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master").Scan(&n); err != nil {
		db.Close()
		return nil, fmt.Errorf("read database: %w", err)
	}
	return &Store{DB: db}, nil
}
