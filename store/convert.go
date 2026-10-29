package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// ConvertDatabase writes a copy of the database at srcPath to a NEW file at
// dstPath, protected with dstPassword (or plain if dstPassword is ""), then checks
// that the copy matches. srcPassword is "" for a plain source. The source is never
// modified, and dstPath must not already exist. If anything goes wrong the new
// file is removed.
//
// Callers should Checkpoint and stop writing to the source first. Both sides are
// handled by the SQLCipher engine, which reads plain databases too.
func ConvertDatabase(srcPath, srcPassword, dstPath, dstPassword string) (err error) {
	// SQLite creates an empty database when asked to open a missing file, so check first
	if info, statErr := os.Stat(srcPath); statErr != nil || info.Size() == 0 {
		return fmt.Errorf("there is no database to convert at %s", srcPath)
	}
	if _, statErr := os.Stat(dstPath); statErr == nil {
		return fmt.Errorf("destination already exists: %s", dstPath)
	}
	defer func() {
		if err != nil {
			removeDatabaseFiles(dstPath)
		}
	}()

	src, err := openCipherDB(srcPath, srcPassword)
	if err != nil {
		return err
	}
	defer src.Close()

	ctx := context.Background()
	conn, err := src.Conn(ctx)
	if err != nil {
		// with a wrong key the driver cannot even finish connecting
		if mapped := wrongKeyOrErr(err); mapped == ErrWrongPassword {
			return mapped
		}
		return fmt.Errorf("open original: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA query_only = ON`); err != nil {
		conn.Close()
		return fmt.Errorf("open original: %w", wrongKeyOrErr(err))
	}
	var probe int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master`).Scan(&probe); err != nil {
		conn.Close()
		if mapped := wrongKeyOrErr(err); mapped == ErrWrongPassword {
			return mapped
		}
		return fmt.Errorf("open original: %w", err)
	}
	if !fts5Available(src) {
		conn.Close()
		return ErrNoFTS5
	}

	attach := fmt.Sprintf(`ATTACH DATABASE '%s' AS target KEY '%s'`, sqlQuote(dstPath), sqlQuote(dstPassword))
	if _, err := conn.ExecContext(ctx, attach); err != nil {
		conn.Close()
		return fmt.Errorf("create new database: %w", err)
	}
	// query_only also blocks writing the attached target, so lift it just for the copy
	if _, err := conn.ExecContext(ctx, `PRAGMA query_only = OFF`); err != nil {
		conn.Close()
		return err
	}
	var ignored sql.NullString
	if err := conn.QueryRowContext(ctx, `SELECT sqlcipher_export('target')`).Scan(&ignored); err != nil {
		conn.Close()
		return fmt.Errorf("copy data: %w", err)
	}
	var userVersion int
	conn.QueryRowContext(ctx, `PRAGMA main.user_version`).Scan(&userVersion)
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`PRAGMA target.user_version = %d`, userVersion)); err != nil {
		conn.Close()
		return err
	}
	if _, err := conn.ExecContext(ctx, `DETACH DATABASE target`); err != nil {
		conn.Close()
		return err
	}
	conn.Close()

	return verifyConversion(src, dstPath, dstPassword)
}

// verifyConversion reopens the new file with its password and checks that every
// table has the same number of rows as the source and that SQLite finds it healthy.
func verifyConversion(src *sql.DB, dstPath, dstPassword string) error {
	dst, err := openCipherDB(dstPath, dstPassword)
	if err != nil {
		return err
	}
	defer dst.Close()

	if enc, _ := IsEncrypted(dstPath); enc != (dstPassword != "") {
		return fmt.Errorf("verification failed: new database is %s, expected %s",
			map[bool]string{true: "protected", false: "plain"}[enc],
			map[bool]string{true: "protected", false: "plain"}[dstPassword != ""])
	}
	want, err := tableRowCounts(src)
	if err != nil {
		return fmt.Errorf("verification failed reading the original: %w", err)
	}
	got, err := tableRowCounts(dst)
	if err != nil {
		return fmt.Errorf("verification failed reading the new database: %w", err)
	}
	var problems []string
	for table, n := range want {
		if got[table] != n {
			problems = append(problems, fmt.Sprintf("%s has %d rows, expected %d", table, got[table], n))
		}
	}
	for table := range got {
		if _, ok := want[table]; !ok {
			problems = append(problems, "unexpected table "+table)
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("verification failed: %s", strings.Join(problems, "; "))
	}
	var integrity string
	if err := dst.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		return fmt.Errorf("verification failed: integrity check said %q (%v)", integrity, err)
	}
	if dstPassword != "" {
		rows, err := dst.Query(`PRAGMA cipher_integrity_check`)
		if err != nil {
			return fmt.Errorf("verification failed: %w", err)
		}
		defer rows.Close()
		if rows.Next() {
			return fmt.Errorf("verification failed: the encrypted file has damaged pages")
		}
	}
	return nil
}

// tableRowCounts returns the row count of every table (including full-text
// search tables) keyed by table name.
func tableRowCounts(db *sql.DB) (map[string]int, error) {
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	rows.Close()
	counts := make(map[string]int, len(names))
	for _, n := range names {
		var c int
		if err := db.QueryRow(`SELECT count(*) FROM "` + strings.ReplaceAll(n, `"`, `""`) + `"`).Scan(&c); err != nil {
			return nil, fmt.Errorf("count %s: %w", n, err)
		}
		counts[n] = c
	}
	return counts, nil
}

func sqlQuote(s string) string { return strings.ReplaceAll(s, "'", "''") }

// removeDatabaseFiles deletes a database file and its write-ahead log files.
func removeDatabaseFiles(path string) {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		os.Remove(path + suffix)
	}
}

// BackupPathFor names the file that keeps the original when a database is
// replaced, e.g. "family-before-password-20261029-153000.db".
func BackupPathFor(dbPath, reason string, t time.Time) string {
	ext := ""
	base := dbPath
	if i := strings.LastIndex(dbPath, "."); i > strings.LastIndexAny(dbPath, `/\`) && i > 0 {
		base, ext = dbPath[:i], dbPath[i:]
	}
	return fmt.Sprintf("%s-%s-%s%s", base, reason, t.Format("20060102-150405"), ext)
}

// ReplaceDatabase puts the database at newPath in place of the one at origPath,
// keeping the original (and its log files) at backupPath. Nothing is deleted. If
// any step fails everything is put back as it was. Both databases must be closed.
func ReplaceDatabase(origPath, newPath, backupPath string) error {
	if _, err := os.Stat(backupPath); err == nil {
		return fmt.Errorf("backup already exists: %s", backupPath)
	}
	if _, err := os.Stat(newPath); err != nil {
		return fmt.Errorf("new database missing: %w", err)
	}

	type move struct{ from, to string }
	var done []move
	undo := func() {
		for i := len(done) - 1; i >= 0; i-- {
			os.Rename(done[i].to, done[i].from)
		}
	}
	rename := func(from, to string) error {
		if err := os.Rename(from, to); err != nil {
			return err
		}
		done = append(done, move{from, to})
		return nil
	}

	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(origPath + suffix); err != nil {
			if suffix == "" {
				return fmt.Errorf("original database missing: %w", err)
			}
			continue
		}
		if err := rename(origPath+suffix, backupPath+suffix); err != nil {
			undo()
			return fmt.Errorf("keep original: %w", err)
		}
	}
	if err := rename(newPath, origPath); err != nil {
		undo()
		return fmt.Errorf("install new database: %w", err)
	}
	return nil
}

// RevertReplacement undoes ReplaceDatabase: whatever is now at origPath is moved
// to discardPath (nothing is deleted) and the file kept at backupPath is put back.
// Used when the replacement turns out not to open. Both databases must be closed.
func RevertReplacement(origPath, backupPath, discardPath string) error {
	if _, err := os.Stat(backupPath); err != nil {
		return fmt.Errorf("the kept original is missing: %w", err)
	}
	if _, err := os.Stat(discardPath); err == nil {
		return fmt.Errorf("%s already exists", discardPath)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(origPath + suffix); err == nil {
			if err := os.Rename(origPath+suffix, discardPath+suffix); err != nil {
				return fmt.Errorf("move the new database aside: %w", err)
			}
		}
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(backupPath + suffix); err == nil {
			if err := os.Rename(backupPath+suffix, origPath+suffix); err != nil {
				return fmt.Errorf("put the original back: %w", err)
			}
		}
	}
	return nil
}
