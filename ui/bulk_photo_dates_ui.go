package ui

import (
	"errors"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"genealogy/store"
)

const (
	bulkModeSet  = "Set Date Taken to:"
	bulkModeKeep = "Keep each item's current date (only write it into the photos)"
)

// showBulkDateDialog sets and/or writes dates for the selected media. It shows a
// live preview of exactly what will happen, asks to confirm, and reports what was done.
func showBulkDateDialog(win fyne.Window, s *store.Store, ids []int64, onDone func()) {
	// Metadata only (no image data), for the preview
	all, err := s.GetAllMedia()
	if err != nil {
		dialog.ShowError(err, win)
		return
	}
	want := make(map[int64]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	var chosen []store.Media
	for _, m := range all {
		if want[m.ID] {
			chosen = append(chosen, m)
		}
	}

	mode := widget.NewRadioGroup([]string{bulkModeSet, bulkModeKeep}, nil)
	mode.SetSelected(bulkModeSet)
	dateEntry := widget.NewEntry()
	dateEntry.SetPlaceHolder("1955-07-01, or 1955, or Jun 1955")
	dateNote := widget.NewLabel("")
	dateNote.Wrapping = fyne.TextWrapWord
	onlyUndated := widget.NewCheck("Only items that have no date yet", nil)
	onlyUndated.SetChecked(true)
	exif := widget.NewCheck("Also write the date into the photos' EXIF data (JPEG photos)", nil)
	exif.SetChecked(true)
	copies := widget.NewCheck("Linked photos: save dated copies beside the originals (originals are never changed)", nil)
	copies.SetChecked(true)
	relink := widget.NewCheck("Link the records to the new copies", nil)
	backup := widget.NewCheck("Make a safety backup of the database first (recommended)", nil)
	backup.SetChecked(true)
	preview := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	preview.Wrapping = fyne.TextWrapWord

	var applyBtn *widget.Button
	// currentOptions reads the form; ok is false while the date is missing or unreadable
	currentOptions := func() (bulkDateOptions, bool) {
		o := bulkDateOptions{
			OnlyUndated:  onlyUndated.Checked,
			WriteEXIF:    exif.Checked,
			SaveCopies:   copies.Checked,
			RelinkCopies: relink.Checked && copies.Checked,
		}
		if mode.Selected == bulkModeKeep {
			o.OnlyUndated = false
			return o, true
		}
		stored, iso, err := normalizeBulkDate(dateEntry.Text)
		switch {
		case strings.TrimSpace(dateEntry.Text) == "":
			dateNote.SetText("")
			return o, false
		case err != nil:
			dateNote.SetText("⚠ " + err.Error())
			return o, false
		case iso != "":
			dateNote.SetText("Complete date: it can be written into the photos' EXIF data.")
		default:
			dateNote.SetText("Partial date: it is saved on the records, but EXIF needs a complete date so photos are not changed.")
		}
		o.SetDate = stored
		return o, true
	}
	refresh := func() {
		onlyUndated.Disable()
		if mode.Selected == bulkModeSet {
			onlyUndated.Enable()
		}
		if copies.Checked {
			relink.Enable()
		} else {
			relink.Disable()
		}
		o, ok := currentOptions()
		if !ok {
			preview.SetText(fmt.Sprintf("%d selected. Enter a date to see what will change.", len(chosen)))
			applyBtn.Disable()
			return
		}
		p := planBulkDates(chosen, o)
		parts := []string{fmt.Sprintf("%d selected", p.Selected)}
		if p.Records > 0 {
			parts = append(parts, fmt.Sprintf("%d records get a new date", p.Records))
		}
		if p.StoredPhotos > 0 {
			parts = append(parts, fmt.Sprintf("%d stored photos get the date in their EXIF data", p.StoredPhotos))
		}
		if p.Copies > 0 {
			parts = append(parts, fmt.Sprintf("%d dated copies are saved", p.Copies))
		}
		if p.Skipped > 0 {
			parts = append(parts, fmt.Sprintf("%d left as they are", p.Skipped))
		}
		preview.SetText(strings.Join(parts, "; ") + ".")
		if p.Records+p.StoredPhotos+p.Copies == 0 {
			applyBtn.Disable()
		} else {
			applyBtn.Enable()
		}
	}
	applyBtn = widget.NewButton("Apply...", nil)
	applyBtn.Importance = widget.HighImportance
	dateEntry.OnChanged = func(string) { refresh() }
	mode.OnChanged = func(string) { refresh() }
	for _, c := range []*widget.Check{onlyUndated, exif, copies, relink} {
		c.OnChanged = func(bool) { refresh() }
	}

	var d dialog.Dialog
	cancel := widget.NewButton("Cancel", func() { d.Hide() })
	applyBtn.OnTapped = func() {
		o, ok := currentOptions()
		if !ok {
			return
		}
		useBackup := backup.Checked
		dialog.ShowConfirm("Apply to Selected Items",
			preview.Text+"\n\nThis cannot be undone from inside the app."+
				map[bool]string{true: " A backup is taken first.", false: " No backup will be taken."}[useBackup]+"\n\nContinue?",
			func(yes bool) {
				if !yes {
					return
				}
				d.Hide()
				runBulkDates(win, s, ids, o, useBackup, onDone)
			}, win)
	}

	form := container.NewVBox(
		widget.NewLabel(fmt.Sprintf("%d item(s) selected.", len(chosen))),
		mode, dateEntry, dateNote, onlyUndated,
		widget.NewSeparator(),
		exif, copies, relink,
		widget.NewSeparator(),
		backup,
		widget.NewSeparator(),
		preview,
		container.NewGridWithColumns(2, cancel, applyBtn),
	)
	d = dialog.NewCustomWithoutButtons("Set / Write Dates", form, win)
	d.Resize(fyne.NewSize(600, d.MinSize().Height))
	d.Show()
	refresh()
}

// runBulkDates runs the change with a progress bar and reports the outcome.
func runBulkDates(win fyne.Window, s *store.Store, ids []int64, o bulkDateOptions, useBackup bool, onDone func()) {
	var res bulkDateResult
	var backupPath string
	runWithProgressBar(win, "Updating Dates", len(ids), func(report func(int, string)) error {
		if useBackup {
			report(0, "Making a safety backup of the database...")
			var err error
			if backupPath, err = createPreMergeBackup(s); err != nil {
				return fmt.Errorf("the safety backup failed, so nothing was changed: %w", err)
			}
		}
		res = applyBulkDates(s, ids, o, report)
		return nil
	}, func(err error) {
		if err != nil {
			dialog.ShowError(errors.New(err.Error()), win)
			return
		}
		dialog.ShowInformation("Dates Updated", describeBulkResult(res, backupPath), win)
		if onDone != nil {
			onDone()
		}
	})
}

// describeBulkResult is the summary shown after a bulk change.
func describeBulkResult(r bulkDateResult, backupPath string) string {
	lines := []string{fmt.Sprintf("%d record(s) updated.", r.RecordsUpdated)}
	if r.StoredWritten > 0 {
		lines = append(lines, fmt.Sprintf("%d stored photo(s) now carry the date in their EXIF data.", r.StoredWritten))
	}
	if r.CopiesSaved > 0 {
		lines = append(lines, fmt.Sprintf("\n%d NEW COPIES of linked photos were saved with the date in their EXIF data. The originals were not changed:", r.CopiesSaved))
		for i, c := range r.Copies {
			if i == 8 {
				lines = append(lines, fmt.Sprintf("  ...and %d more", len(r.Copies)-8))
				break
			}
			lines = append(lines, "  "+c)
		}
		if r.Relinked > 0 {
			lines = append(lines, fmt.Sprintf("%d record(s) now link to their copy.", r.Relinked))
		}
	}
	if r.Skipped > 0 {
		lines = append(lines, fmt.Sprintf("\n%d item(s) were left as they were.", r.Skipped))
	}
	if r.FailureCount > 0 {
		lines = append(lines, fmt.Sprintf("\n%d problem(s):", r.FailureCount))
		for _, f := range r.Failures {
			lines = append(lines, "  "+f)
		}
		if r.FailureCount > len(r.Failures) {
			lines = append(lines, "  ...")
		}
	}
	if backupPath != "" {
		lines = append(lines, "\nSafety backup:\n"+backupPath+"\n(removed automatically after 14 days)")
	}
	return strings.Join(lines, "\n")
}
