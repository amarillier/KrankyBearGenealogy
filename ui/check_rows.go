package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// tapLabel is a label that does something when it is clicked. It is used as the
// name next to a checkbox, so clicking the name ticks the box as well.
type tapLabel struct {
	widget.Label
	onTap func()
}

func newTapLabel(text string) *tapLabel {
	l := &tapLabel{}
	l.ExtendBaseWidget(l)
	l.SetText(text)
	return l
}

// Tapped runs the click action.
func (l *tapLabel) Tapped(*fyne.PointEvent) {
	if l.onTap != nil {
		l.onTap()
	}
}

// Cursor shows a hand over the name, to signal that it can be clicked.
func (l *tapLabel) Cursor() desktop.Cursor { return desktop.PointerCursor }

var (
	_ fyne.Tappable      = (*tapLabel)(nil)
	_ desktop.Cursorable = (*tapLabel)(nil)
)

// newCheckRow makes a list row holding a checkbox and a clickable name that
// stretches across the rest of the row, so clicking anywhere on the row toggles it.
// Fill it with bindCheckRow. Lists recycle their rows, so everything that changes
// per item is set in bindCheckRow, never here.
func newCheckRow() *fyne.Container {
	label := newTapLabel("Name")
	label.Truncation = fyne.TextTruncateEllipsis
	return container.NewBorder(nil, nil, widget.NewCheck("", nil), nil, label)
}

// checkRowParts finds the checkbox and the name in a row made by newCheckRow.
func checkRowParts(row fyne.CanvasObject) (*widget.Check, *tapLabel) {
	var check *widget.Check
	var label *tapLabel
	for _, o := range row.(*fyne.Container).Objects {
		switch w := o.(type) {
		case *widget.Check:
			check = w
		case *tapLabel:
			label = w
		}
	}
	return check, label
}

// bindCheckRow shows text and the checked state in a row made by newCheckRow.
// onChange is called when the person ticks or unticks it, by clicking the box or
// the name, but not by this setup.
func bindCheckRow(row fyne.CanvasObject, text string, checked bool, onChange func(bool)) {
	check, label := checkRowParts(row)
	label.SetText(text)
	check.OnChanged = nil // putting the state in place must not count as a click
	check.SetChecked(checked)
	check.OnChanged = onChange
	label.onTap = func() { check.SetChecked(!check.Checked) } // goes through onChange
}
