package ui

import (
	"testing"

	"fyne.io/fyne/v2/test"
)

func TestClickingTheNameTogglesTheBox(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	row := newCheckRow()
	check, label := checkRowParts(row)

	var changes []bool
	bindCheckRow(row, "Anna Berg (b. 1935)", false, func(on bool) { changes = append(changes, on) })
	if label.Text != "Anna Berg (b. 1935)" || check.Checked || len(changes) != 0 {
		t.Fatalf("binding must not look like a click: text %q checked %v changes %v", label.Text, check.Checked, changes)
	}

	label.Tapped(nil) // click the name
	if !check.Checked || len(changes) != 1 || !changes[0] {
		t.Errorf("after one click on the name: checked %v, changes %v", check.Checked, changes)
	}
	label.Tapped(nil)
	if check.Checked || len(changes) != 2 || changes[1] {
		t.Errorf("a second click should untick: checked %v, changes %v", check.Checked, changes)
	}
	check.SetChecked(true) // clicking the box still works too
	if len(changes) != 3 || !changes[2] {
		t.Errorf("clicking the box: changes %v", changes)
	}
}

// Lists recycle their rows for other items; a recycled row must follow its new item.
func TestRecycledRowFollowsItsNewItem(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	row := newCheckRow()
	var first, second []bool
	bindCheckRow(row, "First", true, func(on bool) { first = append(first, on) })
	bindCheckRow(row, "Second", false, func(on bool) { second = append(second, on) })

	check, label := checkRowParts(row)
	if label.Text != "Second" || check.Checked {
		t.Fatalf("row shows %q checked=%v, want Second unchecked", label.Text, check.Checked)
	}
	label.Tapped(nil)
	if len(first) != 0 || len(second) != 1 || !second[0] {
		t.Errorf("the click went to the old item: first %v second %v", first, second)
	}
}

func TestTapLabelWithoutActionIsHarmless(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	newTapLabel("x").Tapped(nil)
}
