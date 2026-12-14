package ui

import (
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"genealogy/store"
)

// UnlocatedPlace is a place used by an event in the current map scope that has
// no map position, so its event is missing from the map.
type UnlocatedPlace struct {
	Place   string
	Waiting bool     // never looked up yet (as opposed to looked up and not found)
	People  []string // who has an event there, for the report
}

// unlocatedPlacesForPeople finds the places used by the given people's map
// events (birth, death, marriages, current address, life events) that have no
// successful geocode. It mirrors the places GetMarkersForPerson turns into pins.
func unlocatedPlacesForPeople(s *store.Store, ids []int64) []UnlocatedPlace {
	byPlace := map[string]*UnlocatedPlace{}
	var order []string

	check := func(place, who string) {
		if place == "" || isUnknownPlace(place) {
			return
		}
		up, seen := byPlace[place]
		if !seen {
			cached, err := s.GetPlaceGeocode(place)
			if err != nil || (cached != nil && cached.GeocodeStatus == "success") {
				byPlace[place] = nil // located (or unreadable): nothing to report
				return
			}
			up = &UnlocatedPlace{Place: place, Waiting: cached == nil}
			byPlace[place] = up
			order = append(order, place)
		}
		if up == nil {
			return
		}
		for _, p := range up.People {
			if p == who {
				return
			}
		}
		up.People = append(up.People, who)
	}

	for _, id := range ids {
		person, err := s.GetPersonByID(id)
		if err != nil {
			continue
		}
		who := formatPersonName(*person)
		check(person.BirthPlace, who)
		check(person.DeathPlace, who)
		if spouses, err := s.GetSpouses(id); err == nil {
			for _, sp := range spouses {
				check(sp.MarriagePlace, who)
			}
		}
		if person.IsLiving && person.City != "" && !isUnknownPlace(person.City) {
			var parts []string
			for _, p := range []string{person.Address, person.City, person.State, person.Country} {
				if p != "" {
					parts = append(parts, p)
				}
			}
			check(strings.Join(parts, ", "), who)
		}
		if events, err := s.GetEvents(id); err == nil {
			for _, e := range events {
				check(e.Place, who)
			}
		}
	}

	out := make([]UnlocatedPlace, 0, len(order))
	for _, place := range order {
		out = append(out, *byPlace[place])
	}
	return out
}

// scopePersonIDs returns the people whose events the map is currently showing.
func (mv *MapView) scopePersonIDs() []int64 {
	var set map[int64]bool
	switch mv.viewMode {
	case "all":
		people, err := mv.store.GetAllPeople()
		if err != nil {
			return nil
		}
		ids := make([]int64, 0, len(people))
		for _, p := range people {
			ids = append(ids, p.ID)
		}
		return ids
	case "descendants":
		if mv.currentPerson == nil {
			return nil
		}
		set = getDescendantIDs(mv.store, mv.currentPerson.ID, map[int64]bool{})
	case "ancestors":
		if mv.currentPerson == nil {
			return nil
		}
		set = getAncestorIDs(mv.store, mv.currentPerson.ID, map[int64]bool{})
	default:
		if mv.currentPerson == nil {
			return nil
		}
		return []int64{mv.currentPerson.ID}
	}
	ids := make([]int64, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// updateUnlocatedNotice works out, in the background, which places in the
// current view could not be shown, and updates the warning button at the
// bottom of the map to match.
func (mv *MapView) updateUnlocatedNotice() {
	if mv.geoNoticeBtn == nil {
		return
	}
	ids := mv.scopePersonIDs()
	go func() {
		missing := unlocatedPlacesForPeople(mv.store, ids)
		fyne.Do(func() {
			mv.unlocated = missing
			if len(missing) == 0 {
				mv.geoNoticeBtn.Hide()
				return
			}
			noun := "places"
			if len(missing) == 1 {
				noun = "place"
			}
			mv.geoNoticeBtn.SetText(fmt.Sprintf("⚠ %d %s not on the map - details", len(missing), noun))
			mv.geoNoticeBtn.Show()
		})
	}()
}

// showUnlocatedDialog explains which places are missing from the map and why,
// and offers to look them up again right now.
func (mv *MapView) showUnlocatedDialog() {
	var waiting, notFound []UnlocatedPlace
	for _, u := range mv.unlocated {
		if u.Waiting {
			waiting = append(waiting, u)
		} else {
			notFound = append(notFound, u)
		}
	}

	var b strings.Builder
	b.WriteString("Events at these places can't be drawn because they have no map position yet.\n")
	section := func(title string, list []UnlocatedPlace) {
		if len(list) == 0 {
			return
		}
		b.WriteString("\n" + title + "\n")
		for _, u := range list {
			who := strings.Join(u.People, ", ")
			if len(u.People) > 3 {
				who = fmt.Sprintf("%s and %d more", strings.Join(u.People[:3], ", "), len(u.People)-3)
			}
			fmt.Fprintf(&b, "  • %s  (%s)\n", u.Place, who)
		}
	}
	section("Waiting to be looked up - the background geocoder starts a few seconds after the\n"+
		"app opens and checks again every 30 minutes; \"Look Up Now\" does it immediately:", waiting)
	section("Looked up but not found - check the spelling, add the state/country\n"+
		"(e.g. \"Alpharetta, Georgia, USA\"), or map a historical name to its modern one\n"+
		"under Alternate Places:", notFound)

	text := widget.NewLabel(b.String())
	text.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(text)
	scroll.SetMinSize(fyne.NewSize(560, 320))

	var d dialog.Dialog
	lookup := widget.NewButton("Look Up Now", func() {
		d.Hide()
		mv.lookUpUnlocated(append(waiting, notFound...))
	})
	lookup.Importance = widget.HighImportance
	d = dialog.NewCustom("Places Not on the Map", "Close", container.NewBorder(nil, lookup, nil, nil, scroll), mv.window)
	d.Show()
}

// lookUpUnlocated geocodes the given places now (about a second each, as the
// geocoding service requires), then reloads the map.
func (mv *MapView) lookUpUnlocated(list []UnlocatedPlace) {
	if len(list) == 0 {
		return
	}
	var cancelled, finished atomic.Bool
	bar := widget.NewProgressBar()
	status := widget.NewLabel("Looking up places...")
	progress := dialog.NewCustom("Locating Places", "Cancel", container.NewVBox(status, bar), mv.window)
	progress.SetOnClosed(func() {
		if !finished.Load() {
			cancelled.Store(true)
		}
	})
	progress.Resize(fyne.NewSize(460, 140))
	progress.Show()

	go func() {
		found := 0
		var still []string
		for i, u := range list {
			if cancelled.Load() {
				break
			}
			fyne.Do(func() { status.SetText(fmt.Sprintf("%d of %d: %s", i+1, len(list), u.Place)) })
			if pg, err := mv.store.GeocodePlace(store.CleanPlaceName(u.Place)); err == nil && pg != nil && pg.GeocodeStatus == "success" {
				// GeocodePlace caches under the cleaned name; make sure the name the
				// events use is cached too, which is what the map looks up.
				if cached, _ := mv.store.GetPlaceGeocode(u.Place); cached == nil || cached.GeocodeStatus != "success" {
					clone := *pg
					clone.ID = 0
					clone.PlaceName = u.Place
					_ = mv.store.SavePlaceGeocode(&clone)
				}
				found++
			} else {
				still = append(still, u.Place)
			}
			fyne.Do(func() { bar.SetValue(float64(i+1) / float64(len(list))) })
		}

		fyne.Do(func() {
			finished.Store(true)
			progress.Hide()
			msg := fmt.Sprintf("Located %d of %d places.", found, len(list))
			if len(still) > 0 {
				msg += "\n\nStill not found:\n  • " + strings.Join(still, "\n  • ") +
					"\n\nTry adding the state or country to the place name."
			}
			dialog.ShowInformation("Locating Places", msg, mv.window)
			mv.markers = nil // reload pins with the new positions
			mv.refreshMap()
		})
	}()
}
