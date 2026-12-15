package ui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// branchParents and branchChildren connect the pure branch logic to the database.
func (mv *MapView) branchParents(id int64) []branchPerson {
	people, err := mv.store.GetRelatedPeople(id, "parent")
	if err != nil {
		return nil
	}
	out := make([]branchPerson, 0, len(people))
	for _, p := range people {
		out = append(out, branchPerson{ID: p.ID, Name: formatPersonName(p), Birth: p.BirthDate})
	}
	return out
}

func (mv *MapView) branchChildren(id int64) []int64 {
	people, err := mv.store.GetRelatedPeople(id, "child")
	if err != nil {
		return nil
	}
	out := make([]int64, 0, len(people))
	for _, p := range people {
		out = append(out, p.ID)
	}
	return out
}

// setBranches turns branch colouring on for the given ancestors (or off when none).
func (mv *MapView) setBranches(roots []branchPerson) {
	if len(roots) == 0 {
		mv.branches = nil
	} else {
		mv.branches = buildBranchSet(roots, mv.branchChildren)
	}
	mv.updateBranchLegend()
	mv.refreshMap()
}

// updateBranchLegend rebuilds the colour key shown under the view controls.
func (mv *MapView) updateBranchLegend() {
	if mv.branchLegend == nil {
		return
	}
	mv.branchLegend.Objects = nil
	if !mv.branches.Active() {
		mv.branchLegend.Add(widget.NewLabel("Off. Color pins and journeys by descent from chosen ancestors."))
	}
	for i, e := range mv.branches.Legend() {
		sw := canvas.NewRectangle(e.Col)
		sw.StrokeColor = color.Black
		sw.StrokeWidth = 1
		sw.SetMinSize(fyne.NewSize(14, 14))
		text := e.Text
		if i < len(mv.branches.Roots) {
			text = fmt.Sprintf("%s – %d", text, mv.branches.Count(i))
		}
		mv.branchLegend.Add(container.NewHBox(container.NewCenter(sw), widget.NewLabel(text)))
	}
	mv.branchLegend.Refresh()
}

// showBranchDialog lets the user choose the ancestors whose descendants are colored.
func (mv *MapView) showBranchDialog() {
	if mv.currentPerson == nil {
		dialog.ShowInformation("Color by Branch", "Open the map from a person first: the ancestors offered are that person's.", mv.window)
		return
	}
	ref := mv.currentPerson
	all := branchAncestors(ref.ID, 10, mv.branchParents)
	if len(all) == 0 {
		dialog.ShowInformation("Color by Branch", fmt.Sprintf("%s has no recorded ancestors to color by.", formatPersonName(*ref)), mv.window)
		return
	}

	var chosen []branchPerson
	if mv.branches.Active() {
		chosen = append(chosen, mv.branches.Roots...)
	}

	selectedBox := container.NewVBox()
	var rebuild func()
	rebuild = func() {
		selectedBox.Objects = nil
		if len(chosen) == 0 {
			selectedBox.Add(widget.NewLabel("None chosen. Use a preset or search below."))
		}
		for i, r := range chosen {
			i, r := i, r
			sw := canvas.NewRectangle(branchPalette[i])
			sw.StrokeColor = color.Black
			sw.StrokeWidth = 1
			sw.SetMinSize(fyne.NewSize(14, 14))
			rm := widget.NewButton("Remove", func() {
				chosen = append(chosen[:i], chosen[i+1:]...)
				rebuild()
			})
			rm.Importance = widget.LowImportance
			selectedBox.Add(container.NewBorder(nil, nil, container.NewCenter(sw), rm, widget.NewLabel(r.label())))
		}
		selectedBox.Refresh()
	}
	rebuild()

	preset := func(gen int) func() {
		return func() {
			chosen = ancestorsAtGeneration(all, gen)
			rebuild()
		}
	}
	presets := container.NewHBox(
		widget.NewLabel("Presets:"),
		widget.NewButton("Parents", preset(1)),
		widget.NewButton("Grandparents", preset(2)),
		widget.NewButton("Great-grandparents", preset(3)),
	)

	var matches []ancestorChoice
	list := widget.NewList(
		func() int { return len(matches) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.ListItemID, o fyne.CanvasObject) {
			a := matches[id]
			o.(*widget.Label).SetText(fmt.Sprintf("%s – %s", a.label(), generationName(a.Gen)))
		})
	list.OnSelected = func(id widget.ListItemID) {
		a := matches[id]
		list.Unselect(id)
		for _, c := range chosen {
			if c.ID == a.ID {
				return
			}
		}
		if len(chosen) >= maxBranches {
			dialog.ShowInformation("Color by Branch", fmt.Sprintf("At most %d branches can be colored at once.", maxBranches), mv.window)
			return
		}
		chosen = append(chosen, a.branchPerson)
		rebuild()
	}
	search := widget.NewEntry()
	search.SetPlaceHolder("Search " + formatPersonName(*ref) + "'s ancestors by name...")
	refilter := func(text string) {
		matches = filterAncestors(all, text, 200)
		list.Refresh()
	}
	search.OnChanged = refilter
	refilter("")

	intro := widget.NewLabel(fmt.Sprintf(
		"Pins and journeys are colored by which chosen ancestor each person descends from. "+
			"Someone descending from several (cousins who married) is shown in black. "+
			"Ancestors offered are those of %s; choose up to %d.", formatPersonName(*ref), maxBranches))
	intro.Wrapping = fyne.TextWrapWord

	picker := container.New(layout.NewGridWrapLayout(fyne.NewSize(640, 190)), list)
	content := container.NewVBox(intro, presets, widget.NewLabel("Chosen:"), selectedBox, search, picker)

	d := dialog.NewCustomConfirm("Color by Branch", "Apply", "Cancel", container.NewVScroll(content), func(ok bool) {
		if ok {
			mv.setBranches(chosen)
		}
	}, mv.window)
	d.Resize(fyne.NewSize(700, 560))
	d.Show()
}
