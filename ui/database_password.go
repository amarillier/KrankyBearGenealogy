package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"genealogy/config"
	"genealogy/store"
)

const (
	// minPasswordLength is the shortest password accepted. Short ones (an ATM-style
	// PIN) are allowed but flagged, because some people prefer convenience.
	minPasswordLength = 4
	// recommendedPasswordLength is what the strength hint steers people towards.
	recommendedPasswordLength = 8
)

// PasswordStrength describes how good a password is and how to improve it.
type PasswordStrength struct {
	Level int // 0 unusable, 1 weak, 2 fair, 3 good, 4 strong
	Label string
	Tips  []string
}

// OK reports whether the password is long enough to be used at all.
func (p PasswordStrength) OK() bool { return p.Level > 0 }

// commonPasswords are rejected as "weak" however long they are.
var commonPasswords = map[string]bool{
	"password": true, "passw0rd": true, "12345678": true, "123456789": true, "1234567890": true,
	"qwertyui": true, "qwerty123": true, "letmein1": true, "iloveyou": true, "11111111": true,
	"abcd1234": true, "admin123": true, "welcome1": true, "genealogy": true, "family123": true,
}

// passwordStrength rates pw. Four characters is the minimum; eight or more with
// upper and lower case, a digit and a symbol is rated strong.
func passwordStrength(pw string) PasswordStrength {
	runes := []rune(pw)
	if len(runes) < minPasswordLength {
		return PasswordStrength{Level: 0, Label: "Too short",
			Tips: []string{fmt.Sprintf("Use at least %d characters", minPasswordLength)}}
	}
	var lower, upper, digit, symbol bool
	for _, r := range runes {
		switch {
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		default:
			symbol = true
		}
	}
	classes := 0
	for _, has := range []bool{lower, upper, digit, symbol} {
		if has {
			classes++
		}
	}

	var tips []string
	if len(runes) < recommendedPasswordLength {
		tips = append(tips, fmt.Sprintf("Use %d or more characters", recommendedPasswordLength))
	}
	if !(lower && upper) {
		tips = append(tips, "Mix upper and lower case")
	}
	if !digit {
		tips = append(tips, "Add a number")
	}
	if !symbol {
		tips = append(tips, "Add a symbol such as ! or #")
	}

	level := 1
	switch {
	case commonPasswords[strings.ToLower(pw)]:
		level = 1
		tips = append([]string{"This is a very common password"}, tips...)
	case len(runes) >= 12 && classes >= 3:
		level = 4
	case len(runes) >= recommendedPasswordLength && classes >= 3:
		level = 3
	case len(runes) >= recommendedPasswordLength && classes >= 2:
		level = 2
	}
	labels := []string{"", "Weak", "Fair", "Good", "Strong"}
	return PasswordStrength{Level: level, Label: labels[level], Tips: tips}
}

// describeOpenError turns a store error from opening a protected database into
// text for the person using the app.
func describeOpenError(err error) string {
	switch {
	case errors.Is(err, store.ErrWrongPassword):
		return "Incorrect password. Please try again."
	case errors.Is(err, store.ErrNoFTS5):
		return err.Error()
	case err != nil:
		return "Could not open the database: " + err.Error()
	}
	return ""
}

// askDatabasePassword shows a password prompt for the database at path. problem,
// if not empty, is shown above the field (for example after a wrong attempt).
func askDatabasePassword(w fyne.Window, path, problem string, onPassword func(string), onCancel func()) {
	entry := widget.NewPasswordEntry()
	entry.SetPlaceHolder("Password")
	intro := widget.NewLabel(fmt.Sprintf("%s is password protected.", filepath.Base(path)))
	intro.Wrapping = fyne.TextWrapWord
	items := []*widget.FormItem{widget.NewFormItem("", intro)}
	if problem != "" {
		warn := widget.NewLabelWithStyle(problem, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		warn.Wrapping = fyne.TextWrapWord
		items = append(items, widget.NewFormItem("", warn))
	}
	items = append(items, widget.NewFormItem("Password", entry))

	var d *dialog.FormDialog
	d = dialog.NewForm("Unlock Database", "Unlock", "Cancel", items, func(ok bool) {
		if !ok {
			if onCancel != nil {
				onCancel()
			}
			return
		}
		onPassword(entry.Text)
	}, w)
	entry.OnSubmitted = func(string) { d.Submit() }
	d.Resize(fyne.NewSize(420, d.MinSize().Height))
	d.Show()
	w.Canvas().Focus(entry)
}

// openProtectedWithPrompt asks for the password of the protected database at path
// and calls onOpened with the open store. A wrong password asks again; cancelling
// calls onCancel and changes nothing.
func openProtectedWithPrompt(w fyne.Window, path string, onOpened func(*store.Store), onCancel func()) {
	var attempt func(problem string)
	attempt = func(problem string) {
		askDatabasePassword(w, path, problem, func(pw string) {
			progress := dialog.NewCustomWithoutButtons("Unlocking", widget.NewLabel("Checking the password..."), w)
			progress.Show()
			go func() {
				s, err := store.OpenWithPassword(path, pw)
				fyne.Do(func() {
					progress.Hide()
					switch {
					case err == nil:
						onOpened(s)
					case errors.Is(err, store.ErrWrongPassword):
						attempt(describeOpenError(err))
					default:
						dialog.ShowError(errors.New(describeOpenError(err)), w)
						if onCancel != nil {
							onCancel()
						}
					}
				})
			}()
		}, onCancel)
	}
	attempt("")
}

// showUnlockWindow is what the app shows at start-up when the last database is
// password protected. Once the right password is given it builds the normal main
// window; "Open Another Database" lets someone use a different file instead.
func showUnlockWindow(a fyne.App, cfg *config.Config, dbPath string) {
	win := a.NewWindow("KrankyBear Genealogy - Locked")
	unlocked := false
	target := dbPath

	title := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	problem := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	problem.Wrapping = fyne.TextWrapWord
	entry := widget.NewPasswordEntry()
	entry.SetPlaceHolder("Password")
	setTarget := func(path string) {
		target = path
		title.SetText(fmt.Sprintf("🔒 %s is password protected", filepath.Base(path)))
		problem.SetText("")
		entry.SetText("")
	}
	setTarget(dbPath)

	// start builds the main window for an opened store and closes the unlock window
	start := func(s *store.Store, path string) {
		cfg.AddRecentDatabase(path)
		_ = cfg.Save()
		unlocked = true
		runMain(a, s, cfg, path, false)
		win.Close()
	}

	var unlockBtn *widget.Button
	unlock := func() {
		pw := entry.Text
		unlockBtn.Disable()
		problem.SetText("Checking the password...")
		go func() {
			s, err := store.OpenWithPassword(target, pw)
			fyne.Do(func() {
				unlockBtn.Enable()
				if err != nil {
					problem.SetText(describeOpenError(err))
					entry.SetText("")
					win.Canvas().Focus(entry)
					return
				}
				if err := s.InitSchema(); err == nil {
					err = s.MigrateSchema()
				}
				start(s, target)
			})
		}()
	}
	unlockBtn = widget.NewButton("Unlock", unlock)
	unlockBtn.Importance = widget.HighImportance
	entry.OnSubmitted = func(string) { unlock() }

	openOther := widget.NewButton("Open Another Database...", func() {
		fd := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			path := r.URI().Path()
			r.Close()
			enc, encErr := store.IsEncrypted(path)
			if encErr != nil {
				problem.SetText(describeOpenError(encErr))
				return
			}
			if enc {
				setTarget(path)
				win.Canvas().Focus(entry)
				return
			}
			s, err := store.Open(path)
			if err == nil {
				if err = s.InitSchema(); err == nil {
					err = s.MigrateSchema()
				}
			}
			if err != nil {
				problem.SetText(describeOpenError(err))
				return
			}
			start(s, path)
		}, win)
		fd.SetFilter(storageFilter{ext: ".db"})
		fd.Show()
	})
	quit := widget.NewButton("Quit", func() { a.Quit() })

	win.SetContent(container.NewPadded(container.NewVBox(
		title,
		widget.NewLabel("Enter the password to open your family tree."),
		entry, problem,
		container.NewGridWithColumns(3, unlockBtn, openOther, quit),
	)))
	win.Resize(fyne.NewSize(520, 220))
	win.SetOnClosed(func() {
		if !unlocked {
			a.Quit()
		}
	})
	win.CenterOnScreen()
	win.Show()
	win.Canvas().Focus(entry)
	a.Run()
}
