package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"

	"genealogy/store"
)

// Dropping a file onto the main window opens it. Only a KrankyBear database is
// opened directly. Gramps databases also end in ".db", and opening one as ours
// could change it, so what is inside the file is checked first. Other kinds of
// genealogy files get a pointer to the right import.

type dbKind int

const (
	dbKindUnknown   dbKind = iota // readable, but not a genealogy database we know
	dbKindOurs                    // a KrankyBear database
	dbKindGramps                  // a Gramps SQLite database
	dbKindProtected               // password protected (so presumably ours)
	dbKindUnreadable
)

// detectDatabaseKind looks inside a .db file without changing it.
func detectDatabaseKind(path string) dbKind {
	s, err := store.OpenReadOnly(path)
	if errors.Is(err, store.ErrPasswordRequired) {
		return dbKindProtected
	}
	if err != nil {
		return dbKindUnreadable
	}
	defer s.Close()
	has := func(table string) bool {
		var name string
		err := s.DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
		return err == nil
	}
	switch {
	case has("persons"):
		return dbKindOurs
	case has("person") && has("family"):
		return dbKindGramps
	}
	return dbKindUnknown
}

// dropDecision is what to do with a dropped file.
type dropDecision struct {
	OpenPath string // a database to open; empty when there is nothing to open
	Title    string // when set, a message to show instead
	Message  string
}

// decideDrop works out what dropping these files should do.
func decideDrop(paths []string) dropDecision {
	if len(paths) == 0 {
		return dropDecision{}
	}
	if len(paths) > 1 {
		return dropDecision{Title: "Drop One File", Message: "Drop a single file at a time."}
	}
	path := paths[0]
	name := filepath.Base(path)
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".db":
		switch detectDatabaseKind(path) {
		case dbKindOurs, dbKindProtected:
			return dropDecision{OpenPath: path}
		case dbKindGramps:
			return dropDecision{Title: "Gramps Database", Message: fmt.Sprintf(
				"%s is a Gramps database, so it was not opened. Use File → Import Gramps to bring its people into a KrankyBear database.", name)}
		case dbKindUnreadable:
			return dropDecision{Title: "Cannot Read File", Message: fmt.Sprintf("%s could not be read as a database.", name)}
		}
		return dropDecision{Title: "Not a Genealogy Database", Message: fmt.Sprintf(
			"%s is not a KrankyBear database (it has no people table), so it was not opened.", name)}
	case ".ged", ".gedcom":
		return dropDecision{Title: "GEDCOM File", Message: fmt.Sprintf(
			"%s is a GEDCOM file. Use File → Import GEDCOM to bring it in (you can create a new database for it).", name)}
	case ".gno":
		return dropDecision{Title: "GenoPro File", Message: fmt.Sprintf("%s is a GenoPro file. Use File → Import GenoPro to bring it in.", name)}
	case ".zip":
		return dropDecision{Title: "Zip File", Message: fmt.Sprintf(
			"%s is a zip file. If it was exported from KrankyBear (a GEDCOM with its photos), use File → Import GEDCOM and choose the zip.", name)}
	}
	return dropDecision{Title: "Unsupported File", Message: fmt.Sprintf(
		"%s is not a file KrankyBear can open. Drop a KrankyBear database (.db).", name)}
}

// setupFileDrop makes dropping a database file on the window open it.
func setupFileDrop(w fyne.Window, getStore func() *store.Store, reload func(string, ...bool)) {
	w.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		var paths []string
		for _, u := range uris {
			if u != nil && u.Scheme() == "file" {
				paths = append(paths, u.Path())
			}
		}
		go func() {
			d := decideDrop(paths)
			fyne.Do(func() {
				switch {
				case d.OpenPath != "":
					if cur, _ := databaseFilePath(getStore()); cur != "" && resolvedPath(cur) == resolvedPath(d.OpenPath) {
						dialog.ShowInformation("Already Open", filepath.Base(d.OpenPath)+" is the database you already have open.", w)
						return
					}
					reload(d.OpenPath)
				case d.Title != "":
					dialog.ShowInformation(d.Title, d.Message, w)
				}
			})
		}()
	})
}
