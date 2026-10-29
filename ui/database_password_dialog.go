package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"genealogy/store"
)

// databaseEnv is what the password dialogs need from the running main window.
type databaseEnv struct {
	win      fyne.Window
	getStore func() *store.Store
	getPath  func() string
	reload   func(string, ...bool) // switches the app to a database
	pauseBG  func()                // stops background writers (geocoding)
	resumeBG func()                // starts them again on the current store
}

// preopenedStores hands a store that was already opened (with its password) to
// the next reload of that path, so the reload does not ask for the password again.
var preopenedStores = map[string]*store.Store{}

const experimentalWarning = "EXPERIMENTAL FEATURE. Password protection is new. Keep backup copies of your data in a " +
	"safe place, and do not rely on it as your only copy. There is NO way to recover a lost password: without it " +
	"nobody, including the developer, can open the database."

// showDatabasePasswordDialog is the "Database Password..." window: it shows
// whether the open database is protected and offers set, change or remove.
func showDatabasePasswordDialog(env databaseEnv) {
	s := env.getStore()
	path := env.getPath()
	protected := s.Encrypted()

	status := widget.NewLabelWithStyle("🔓 This database is not password protected.", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	if protected {
		status.SetText("🔒 This database is password protected.")
	}
	file := widget.NewLabelWithStyle(filepath.Base(path), fyne.TextAlignCenter, fyne.TextStyle{Italic: true})
	warn := widget.NewLabel(experimentalWarning)
	warn.Wrapping = fyne.TextWrapWord
	note := widget.NewLabel("Protecting a database makes a new, encrypted copy and checks it before switching to it. " +
		"Your current file is kept next to it (with a date in its name) until you delete it yourself.")
	note.Wrapping = fyne.TextWrapWord

	var d dialog.Dialog
	var buttons *fyne.Container
	if protected {
		buttons = container.NewGridWithColumns(2,
			widget.NewButton("Change Password...", func() { d.Hide(); startPasswordChange(env, true) }),
			widget.NewButton("Remove Password...", func() { d.Hide(); startPasswordRemoval(env) }),
		)
	} else {
		set := widget.NewButton("Set Password...", func() { d.Hide(); startPasswordChange(env, false) })
		set.Importance = widget.HighImportance
		buttons = container.NewGridWithColumns(1, set)
	}
	content := container.NewVBox(status, file, widget.NewSeparator(), warn, note, widget.NewSeparator(), buttons)
	d = dialog.NewCustom("Database Password", "Close", content, env.win)
	d.Resize(fyne.NewSize(520, d.MinSize().Height))
	d.Show()
}

// askCurrentPassword asks for the password of the open (protected) database.
func askCurrentPassword(env databaseEnv, purpose string, onPassword func(string)) {
	entry := widget.NewPasswordEntry()
	entry.SetPlaceHolder("Current password")
	intro := widget.NewLabel(purpose)
	intro.Wrapping = fyne.TextWrapWord
	var d *dialog.FormDialog
	d = dialog.NewForm("Current Password", "Continue", "Cancel", []*widget.FormItem{
		widget.NewFormItem("", intro), widget.NewFormItem("Password", entry),
	}, func(ok bool) {
		if ok {
			onPassword(entry.Text)
		}
	}, env.win)
	entry.OnSubmitted = func(string) { d.Submit() }
	d.Resize(fyne.NewSize(440, d.MinSize().Height))
	d.Show()
	env.win.Canvas().Focus(entry)
}

// startPasswordChange sets a password on a plain database, or (change=true)
// replaces the password of a protected one.
func startPasswordChange(env databaseEnv, change bool) {
	if !change {
		askNewPassword(env, "Set Password", "Protect Database", func(newPw string) {
			applyPasswordChange(env, "", newPw, "before-password")
		})
		return
	}
	askCurrentPassword(env, "Enter the current password to confirm it is you.", func(current string) {
		askNewPassword(env, "Change Password", "Change Password", func(newPw string) {
			applyPasswordChange(env, current, newPw, "before-password-change")
		})
	})
}

// startPasswordRemoval turns a protected database back into a plain one.
func startPasswordRemoval(env databaseEnv) {
	askCurrentPassword(env, "Enter the current password to remove it. The database will no longer be encrypted.", func(current string) {
		dialog.ShowConfirm("Remove Password",
			"Remove the password? Anyone with the file will be able to read your family tree.\n\n"+
				"A copy of the protected database is kept beside it.",
			func(ok bool) {
				if ok {
					applyPasswordChange(env, current, "", "before-password-removal")
				}
			}, env.win)
	})
}

// askNewPassword collects a new password twice, with a live strength hint. It
// accepts anything of at least minPasswordLength characters, recommending more.
func askNewPassword(env databaseEnv, title, okLabel string, onChosen func(string)) {
	pw := widget.NewPasswordEntry()
	pw.SetPlaceHolder("New password")
	confirm := widget.NewPasswordEntry()
	confirm.SetPlaceHolder("Repeat the password")

	strength := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	tips := widget.NewLabel("")
	tips.Wrapping = fyne.TextWrapWord
	update := func(string) {
		if pw.Text == "" {
			strength.SetText(fmt.Sprintf("Use at least %d characters; %d or more is recommended.", minPasswordLength, recommendedPasswordLength))
			tips.SetText("")
			return
		}
		st := passwordStrength(pw.Text)
		strength.SetText("Strength: " + st.Label)
		if len(st.Tips) > 0 {
			tips.SetText("To make it stronger: " + joinTips(st.Tips))
		} else {
			tips.SetText("")
		}
	}
	pw.OnChanged = update
	update("")

	ack := widget.NewCheck("I understand that a lost password cannot be recovered", nil)
	problem := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	problem.Wrapping = fyne.TextWrapWord
	warn := widget.NewLabel(experimentalWarning)
	warn.Wrapping = fyne.TextWrapWord

	var d dialog.Dialog
	submit := func() {
		switch {
		case !passwordStrength(pw.Text).OK():
			problem.SetText(fmt.Sprintf("The password must be at least %d characters.", minPasswordLength))
		case pw.Text != confirm.Text:
			problem.SetText("The two passwords do not match.")
		case !ack.Checked:
			problem.SetText("Please tick the box to confirm you understand.")
		default:
			d.Hide()
			onChosen(pw.Text)
		}
	}
	confirm.OnSubmitted = func(string) { submit() }
	ok := widget.NewButton(okLabel, submit)
	ok.Importance = widget.HighImportance
	cancel := widget.NewButton("Cancel", func() { d.Hide() })

	content := container.NewVBox(
		warn, widget.NewSeparator(),
		widget.NewForm(widget.NewFormItem("Password", pw), widget.NewFormItem("Confirm", confirm)),
		strength, tips, ack, problem,
		container.NewGridWithColumns(2, cancel, ok),
	)
	d = dialog.NewCustomWithoutButtons(title, content, env.win)
	d.Resize(fyne.NewSize(520, d.MinSize().Height))
	d.Show()
	env.win.Canvas().Focus(pw)
}

func joinTips(tips []string) string {
	out := ""
	for i, t := range tips {
		if i > 0 {
			out += "; "
		}
		out += t
	}
	return out + "."
}

// passwordChange is the result of converting and swapping the database file.
type passwordChange struct {
	newStore *store.Store
	backup   string
}

// applyPasswordChange converts the open database to newPw ("" = no password),
// swaps the new file into place keeping the original beside it, and switches the
// app to it. current is the existing password ("" if the database is plain). If
// anything fails, the original is left (or put back) as it was.
func applyPasswordChange(env databaseEnv, current, newPw, reason string) {
	path := env.getPath()
	old := env.getStore()
	backup := store.BackupPathFor(path, reason, time.Now())
	tmp := path + ".converting"

	env.pauseBG()
	var result passwordChange
	closedOld := false
	runWithProgress(env.win, "Updating Password", "Making an encrypted copy and checking it. Please wait...", func() error {
		if err := old.Checkpoint(); err != nil {
			return fmt.Errorf("prepare database: %w", err)
		}
		if err := store.ConvertDatabase(path, current, tmp, newPw); err != nil {
			return err
		}
		// The copy is verified. Close the open database so its file can be moved.
		old.Close()
		closedOld = true
		if err := store.ReplaceDatabase(path, tmp, backup); err != nil {
			return err
		}
		var st *store.Store
		var err error
		if newPw != "" {
			st, err = store.OpenWithPassword(path, newPw)
		} else {
			st, err = store.Open(path)
		}
		if err == nil {
			err = st.InitSchema()
			if err == nil {
				err = st.MigrateSchema()
			}
		}
		if err != nil {
			if st != nil {
				st.Close()
			}
			// The new file will not open: put the original back
			if revertErr := store.RevertReplacement(path, backup, store.BackupPathFor(path, "failed-password", time.Now())); revertErr != nil {
				return fmt.Errorf("the new database would not open (%v) and the original could not be put back (%v): your original is at %s", err, revertErr, backup)
			}
			return fmt.Errorf("the new database would not open, so your original was put back: %w", err)
		}
		result = passwordChange{newStore: st, backup: backup}
		return nil
	}, func(err error) {
		if err != nil {
			// Nothing changed (or the original was restored). Reopen it if we closed it.
			if closedOld {
				env.reload(path, true)
			} else {
				env.resumeBG()
			}
			msg := err.Error()
			if errors.Is(err, store.ErrWrongPassword) {
				msg = "The current password is not correct. Nothing was changed."
			}
			dialog.ShowError(errors.New(msg), env.win)
			return
		}
		preopenedStores[path] = result.newStore
		env.reload(path, true)

		var text string
		switch {
		case newPw == "":
			text = "The password was removed and the database is no longer encrypted."
		case current == "":
			text = "The database is now password protected. You will be asked for the password whenever you open it."
		default:
			text = "The password was changed."
		}
		text += fmt.Sprintf("\n\nYour previous database file was kept as:\n%s\n\n"+
			"Once you have checked that the new database opens correctly, delete that file yourself. "+
			"(Deleting a file does not securely erase it from the disk.)", result.backup)
		dialog.ShowInformation("Done", text, env.win)
	})
}
