package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	sqlcipher "github.com/sjzar/go-sqlcipher" // the SQLCipher engine, used for password-protected databases
)

// Password-protected databases use SQLCipher (AES-256, authenticated pages);
// everything else keeps using the plain SQLite engine, so people who do not
// set a password are unaffected.
//
// IMPORTANT: the SQLCipher driver only includes full-text search (FTS5) when the
// program is built with the "sqlite_fts5" tag. Opening a protected database
// without it fails with ErrNoFTS5 rather than silently losing search.

var (
	// ErrPasswordRequired is returned by Open for a password-protected database.
	ErrPasswordRequired = errors.New("this database is password protected")
	// ErrWrongPassword is returned when a password does not open the database.
	ErrWrongPassword = errors.New("incorrect password, or the file is not a database")
	// ErrNotEncrypted is returned when a password is supplied for a plain database.
	ErrNotEncrypted = errors.New("this database is not password protected")
	// ErrNoFTS5 means the program was built without the sqlite_fts5 tag.
	ErrNoFTS5 = errors.New("this build cannot open password-protected databases: it was compiled without full-text search support (build with -tags sqlite_fts5)")
)

const sqliteHeader = "SQLite format 3\x00"

// IsEncrypted reports whether the file at path is password protected. A plain
// SQLite database starts with a fixed header; a SQLCipher database has none (its
// first bytes look random). A missing or empty file is not encrypted.
func IsEncrypted(path string) (bool, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	header := make([]byte, len(sqliteHeader))
	n, err := io.ReadFull(f, header)
	if n == 0 && (err == io.EOF || err == nil) {
		return false, nil // empty file
	}
	if err != nil && err != io.ErrUnexpectedEOF {
		return false, err
	}
	return string(header[:n]) != sqliteHeader, nil
}

// Encrypted reports whether this store is a password-protected database.
func (s *Store) Encrypted() bool { return s != nil && s.encrypted }

// Open opens (and creates directories for) the plain SQLite DB at path. It
// returns ErrPasswordRequired if the file is password protected; use
// OpenWithPassword for those.
func Open(path string) (*Store, error) {
	if enc, err := IsEncrypted(path); err != nil {
		return nil, err
	} else if enc {
		return nil, ErrPasswordRequired
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir data dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	return finishOpen(db, false)
}

// OpenWithPassword opens the password-protected database at path, or creates a
// new protected one if the file does not exist. It returns ErrWrongPassword for a
// bad password and ErrNotEncrypted if the file is a plain database.
func OpenWithPassword(path, password string) (*Store, error) {
	if password == "" {
		return nil, ErrWrongPassword
	}
	if enc, err := IsEncrypted(path); err != nil {
		return nil, err
	} else if !enc {
		if _, statErr := os.Stat(path); statErr == nil {
			if info, _ := os.Stat(path); info != nil && info.Size() > 0 {
				return nil, ErrNotEncrypted
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir data dir: %w", err)
	}
	db, err := openCipherDB(path, password)
	if err != nil {
		return nil, err
	}
	// Every pooled connection applies the key as it connects, so the first query
	// is also the password check
	if err := probeKey(db); err != nil {
		db.Close()
		return nil, err
	}
	if !fts5Available(db) {
		db.Close()
		return nil, ErrNoFTS5
	}
	return finishOpen(db, true)
}

// probeKey runs the first query on a keyed connection. SQLite reports a wrong or
// missing key as "file is not a database"; anything else (permissions, a bad path,
// a full disk) is a different problem and is returned as itself.
func probeKey(db *sql.DB) error {
	var n int
	err := db.QueryRow(`SELECT count(*) FROM sqlite_master`).Scan(&n)
	if err == nil {
		return nil
	}
	if mapped := wrongKeyOrErr(err); mapped == ErrWrongPassword {
		return mapped
	}
	return fmt.Errorf("open database: %w", err)
}

// finishOpen applies the connection settings shared by both engines.
func finishOpen(db *sql.DB, encrypted bool) (*Store, error) {
	// Allow a few concurrent connections for better UI responsiveness with background operations
	// SQLite with WAL mode can handle multiple readers + one writer
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	if encrypted {
		// Each new connection to a protected database spends ~0.15s deriving the key
		// (deliberately slow), so keep the whole pool open instead of reconnecting
		db.SetMaxIdleConns(5)
	}

	// Enable foreign keys and WAL for better concurrency.
	if _, err := db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}
	if _, err := db.Exec("PRAGMA journal_mode = WAL;"); err != nil {
		// non-fatal
	}
	return &Store{DB: db, encrypted: encrypted}, nil
}

// keyedConnector opens SQLCipher connections; every pooled connection applies the
// key as it connects.
type keyedConnector struct {
	drv *sqlcipher.SQLiteDriver
	dsn string
}

func (c keyedConnector) Connect(context.Context) (driver.Conn, error) { return c.drv.Open(c.dsn) }
func (c keyedConnector) Driver() driver.Driver                        { return c.drv }

// openCipherDB opens the SQLCipher database at path with password ("" opens a
// plain database).
//
// The driver applies the key itself, first thing on each new connection (it must
// come before the driver's own PRAGMAs, which cannot read an encrypted file), by
// building the SQL `PRAGMA key = "<password>";` WITHOUT escaping the password. So
// the password is escaped here the way SQL requires inside double quotes: each '"'
// is doubled. The result is the ordinary SQLCipher passphrase, so the file opens
// with the same password in other SQLCipher tools such as DB Browser for SQLite.
func openCipherDB(path, password string) (*sql.DB, error) {
	if strings.Contains(path, "?") {
		return nil, fmt.Errorf("database path may not contain '?': %s", path)
	}
	if strings.ContainsRune(password, 0) {
		return nil, fmt.Errorf("the password may not contain a NUL character")
	}
	dsn := path
	if password != "" {
		dsn += "?_pragma_key=" + url.QueryEscape(strings.ReplaceAll(password, `"`, `""`))
	}
	return sql.OpenDB(keyedConnector{drv: &sqlcipher.SQLiteDriver{}, dsn: dsn}), nil
}

// wrongKeyOrErr maps SQLite's "file is not a database" (what a wrong or missing
// key looks like) to ErrWrongPassword and leaves any other error as it is.
func wrongKeyOrErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "file is not a database") {
		return ErrWrongPassword
	}
	return err
}

// fts5Available reports whether the connected engine has full-text search.
func fts5Available(db *sql.DB) bool {
	var n int
	err := db.QueryRow(`SELECT count(*) FROM pragma_compile_options WHERE compile_options = 'ENABLE_FTS5'`).Scan(&n)
	return err == nil && n > 0
}

// Checkpoint folds the write-ahead log into the main database file, so the file
// alone holds everything (needed before copying or converting it).
func (s *Store) Checkpoint() error {
	_, err := s.DB.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}
