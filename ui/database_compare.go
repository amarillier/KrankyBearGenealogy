package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"genealogy/config"
	"genealogy/store"
)

// The compare window lists the open database and the recent ones side by side, so
// copies of the same family tree can be told apart: which is newest, which has the
// life events or media added, and how they differ in size.

// dbCompareRow is what is known about one database in the comparison.
type dbCompareRow struct {
	Path      string
	IsOpen    bool
	Missing   bool   // the file no longer exists
	Protected bool   // password protected, so its contents cannot be read
	Err       string // the file exists but could not be read
	FileSize  int64
	Modified  time.Time
	Stats     store.DatabaseStats // counts and dates; valid only when Readable()
	Focus     string
}

// Readable reports whether the database's contents were read.
func (r dbCompareRow) Readable() bool { return !r.Missing && !r.Protected && r.Err == "" }

var compareHeaders = []string{"Database", "Folder", "Last Saved", "Size", "People", "Life Events", "Media", "Last Change", "Focus Person"}

// compareColumnWidths sizes each column to fit its longest text, within limits, so
// names and folders are not cut short when there is room. The user can still drag
// a heading's edge to change a width.
func compareColumnWidths(cells [][]string) []float32 {
	const perChar, padding, minW, maxW = 7.6, 30, 70, 460
	widths := make([]float32, len(compareHeaders))
	for c, h := range compareHeaders {
		longest := len([]rune(h)) + 2 // headings are bold
		for _, row := range cells {
			if n := len([]rune(row[c])); n > longest {
				longest = n
			}
		}
		w := float32(longest)*perChar + padding
		if w < minW {
			w = minW
		}
		if w > maxW {
			w = maxW
		}
		widths[c] = w
	}
	return widths
}

// inspectDatabaseForCompare reads one database without changing it. The open
// database is read through its own connection; the others are opened read-only.
func inspectDatabaseForCompare(path string, open *store.Store, cfg *config.Config) dbCompareRow {
	row := dbCompareRow{Path: path, IsOpen: open != nil}
	st, err := os.Stat(path)
	if err != nil {
		row.Missing = true
		return row
	}
	row.FileSize, row.Modified = st.Size(), st.ModTime()

	s := open
	if s == nil {
		ro, err := store.OpenReadOnly(path)
		switch {
		case errors.Is(err, store.ErrPasswordRequired):
			row.Protected = true
			return row
		case err != nil:
			row.Err = err.Error()
			return row
		}
		defer ro.Close()
		s = ro
	}
	stats, err := s.GetDatabaseStats()
	if err != nil {
		row.Err = err.Error()
		return row
	}
	row.Stats = *stats
	row.Focus = focusPersonSummary(s, cfg, path)
	return row
}

// sortCompareRows puts the open database first, then the rest with the most
// recently changed first; unreadable ones go last.
func sortCompareRows(rows []dbCompareRow) {
	rank := func(r dbCompareRow) int {
		switch {
		case r.IsOpen:
			return 0
		case r.Readable():
			return 1
		case r.Protected || r.Err != "":
			return 2
		}
		return 3
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if a.Readable() && b.Readable() {
			return a.Stats.LastChange.After(b.Stats.LastChange)
		}
		return false
	})
}

// compareCells builds the text of every table cell (header excluded). Counts that
// differ from the open database show the difference, e.g. "1,400 (+2)", and the
// most recently changed database is starred.
func compareCells(rows []dbCompareRow) [][]string {
	var open *dbCompareRow
	var newest time.Time
	for i := range rows {
		if rows[i].IsOpen {
			open = &rows[i]
		}
		if rows[i].Readable() && rows[i].Stats.LastChange.After(newest) {
			newest = rows[i].Stats.LastChange
		}
	}

	count := func(r dbCompareRow, get func(store.DatabaseStats) int) string {
		n := get(r.Stats)
		out := formatCount(n)
		if open != nil && !r.IsOpen && open.Readable() {
			if d := n - get(open.Stats); d != 0 {
				out += fmt.Sprintf(" (%+d)", d)
			}
		}
		return out
	}

	var out [][]string
	for _, r := range rows {
		name := filepath.Base(r.Path)
		if r.IsOpen {
			name = "● " + name + " (open)"
		}
		cells := []string{name, filepath.Dir(r.Path), "", "", "", "", "", "", ""}
		switch {
		case r.Missing:
			cells[2] = "file not found"
		case r.Protected:
			cells[2], cells[3] = formatInfoTime(r.Modified), formatBytes(r.FileSize)
			cells[4] = "🔒 password protected"
		case r.Err != "":
			cells[2], cells[3] = formatInfoTime(r.Modified), formatBytes(r.FileSize)
			cells[4] = "could not be read"
		default:
			cells[2], cells[3] = formatInfoTime(r.Modified), formatBytes(r.FileSize)
			cells[4] = count(r, func(s store.DatabaseStats) int { return s.TotalPeople })
			cells[5] = count(r, func(s store.DatabaseStats) int { return s.TotalEvents })
			cells[6] = count(r, func(s store.DatabaseStats) int { return s.TotalMedia })
			cells[7] = formatInfoTime(r.Stats.LastChange)
			if !r.Stats.LastChange.IsZero() && r.Stats.LastChange.Equal(newest) && len(rows) > 1 {
				cells[7] += " ★"
			}
			cells[8] = r.Focus
		}
		out = append(out, cells)
	}
	return out
}

// formatCount writes a number with thousands separators.
func formatCount(n int) string {
	s := fmt.Sprintf("%d", n)
	if n < 1000 && n > -1000 {
		return s
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// compareDatabasePaths lists the databases to compare: the open one, then each
// recent one once (the same file reached by two paths is listed once).
func compareDatabasePaths(openPath string, recent []string) []string {
	seen := map[string]bool{}
	var paths []string
	add := func(p string) {
		if p == "" {
			return
		}
		if key := resolvedPath(p); !seen[key] {
			seen[key] = true
			paths = append(paths, p)
		}
	}
	add(openPath)
	for _, p := range recent {
		add(p)
	}
	return paths
}

// createCompareTab builds the "Compare" tab of the Database Info window. The other
// databases are read only when the tab is first shown. The returned function does
// that loading.
func createCompareTab(win fyne.Window, s *store.Store, cfg *config.Config, reload func(string, ...bool)) (fyne.CanvasObject, func()) {
	openPath, _ := databaseFilePath(s)

	status := widget.NewLabel("Select this tab to read the recent databases.")
	status.Wrapping = fyne.TextWrapWord
	pathLabel := widget.NewLabel("Select a row to see its full path.")
	pathLabel.Wrapping = fyne.TextWrapBreak
	body := container.NewStack(widget.NewLabel(""))
	content := container.NewBorder(status, pathLabel, nil, nil, body)

	loaded := false
	var load func()
	load = func() {
		if loaded {
			return
		}
		loaded = true
		paths := compareDatabasePaths(openPath, cfg.RecentDatabases)
		status.SetText(fmt.Sprintf("Reading %d databases...", len(paths)))
		go func() {
			rows := make([]dbCompareRow, 0, len(paths))
			for _, p := range paths {
				var open *store.Store
				if openPath != "" && resolvedPath(p) == resolvedPath(openPath) {
					open = s
				}
				rows = append(rows, inspectDatabaseForCompare(p, open, cfg))
			}
			sortCompareRows(rows)
			cells := compareCells(rows)

			fyne.Do(func() {
				// A real header row: it stays in view while the rows scroll, and
				// dragging the edge of a heading widens that column.
				table := widget.NewTableWithHeaders(
					func() (int, int) { return len(cells), len(compareHeaders) },
					func() fyne.CanvasObject {
						l := widget.NewLabel("")
						l.Truncation = fyne.TextTruncateEllipsis
						return l
					},
					func(id widget.TableCellID, o fyne.CanvasObject) {
						l := o.(*widget.Label)
						l.TextStyle = fyne.TextStyle{Bold: rows[id.Row].IsOpen && id.Col == 0}
						l.SetText(cells[id.Row][id.Col])
					})
				table.CreateHeader = func() fyne.CanvasObject {
					return widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
				}
				table.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
					l := o.(*widget.Label)
					if id.Row < 0 && id.Col >= 0 && id.Col < len(compareHeaders) {
						l.SetText(compareHeaders[id.Col])
					} else {
						l.SetText("")
					}
				}
				for i, w := range compareColumnWidths(cells) {
					table.SetColumnWidth(i, w)
				}

				selected := -1
				copyBtn := widget.NewButton("Copy Path", func() {
					if selected >= 0 {
						fyne.CurrentApp().Clipboard().SetContent(rows[selected].Path)
					}
				})
				openBtn := widget.NewButton("Open This Database", func() {
					if selected < 0 {
						return
					}
					path := rows[selected].Path
					win.Close()
					reload(path)
				})
				copyBtn.Disable()
				openBtn.Disable()

				// One click removes the databases whose files have been deleted or moved.
				var missing []string
				for _, r := range rows {
					if r.Missing {
						missing = append(missing, r.Path)
					}
				}
				removeBtn := widget.NewButton("Remove Missing from Recent", func() {
					names := make([]string, 0, len(missing))
					for _, m := range missing {
						names = append(names, "  • "+m)
					}
					dialog.ShowConfirm("Remove Missing Databases",
						fmt.Sprintf("Remove these %d databases from the recent list? The files are already gone, so nothing is deleted.\n\n%s",
							len(missing), strings.Join(names, "\n")),
						func(ok bool) {
							if !ok {
								return
							}
							cfg.RemoveRecentDatabases(missing)
							if err := cfg.Save(); err != nil {
								dialog.ShowError(fmt.Errorf("Failed to save the recent list: %w", err), win)
								return
							}
							loaded = false
							load() // show the list again without them (File ▸ Recent Files updates on next start)
						}, win)
				})
				if len(missing) == 0 {
					removeBtn.Disable()
				}

				table.OnSelected = func(id widget.TableCellID) {
					selected = id.Row
					r := rows[selected]
					pathLabel.SetText(r.Path)
					copyBtn.Enable()
					if r.IsOpen || r.Missing {
						openBtn.Disable()
					} else {
						openBtn.Enable()
					}
				}

				status.SetText(fmt.Sprintf("%d databases. Counts show the difference from the open database; ★ marks the most recently changed. "+
					"Databases are only read, never changed. Drag the edge of a heading to widen a column.", len(rows)))
				body.Objects = []fyne.CanvasObject{container.NewBorder(nil, container.NewGridWithColumns(3, copyBtn, openBtn, removeBtn), nil, nil, table)}
				body.Refresh()
			})
		}()
	}
	return content, load
}
