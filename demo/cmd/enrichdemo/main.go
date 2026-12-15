// Command enrichdemo adds the demo's life events, extra marriages and map places to
// an existing demo database, such as one that already has media attached. It
// skips anything already there, so it can be run again safely. A copy of the
// database is kept next to it with the extension .bak.
//
//	go run -tags sqlite_fts5 ./demo/cmd/enrichdemo data/demo.db
package main

import (
	"fmt"
	"io"
	"os"

	"genealogy/demo"
	"genealogy/store"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: enrichdemo <demo.db>")
		os.Exit(2)
	}
	path := os.Args[1]
	if err := run(path); err != nil {
		fmt.Fprintln(os.Stderr, "enrichdemo:", err)
		os.Exit(1)
	}
}

func run(path string) error {
	if err := backup(path, path+".bak"); err != nil {
		return fmt.Errorf("keeping a backup: %w", err)
	}
	s, err := store.Open(path)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.MigrateSchema(); err != nil {
		return err
	}
	rep, err := demo.AddDemoExtras(s)
	if err != nil {
		return err
	}
	fmt.Printf("Added %s.\nBackup of the original: %s.bak\n", rep, path)
	return nil
}

func backup(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
