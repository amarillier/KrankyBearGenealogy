package importer

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"genealogy/store"
)

// GrampsPersonJSON represents the JSON structure stored in Gramps person.json_data
type GrampsPersonJSON struct {
	Handle           string            `json:"handle"`
	GrampsID         string            `json:"gramps_id"`
	Gender           int               `json:"gender"`
	PrimaryName      GrampsName        `json:"primary_name"`
	AlternateNames   []GrampsName      `json:"alternate_names"`
	EventRefList     []GrampsEventRef  `json:"event_ref_list"`
	FamilyList       []string          `json:"family_list"`
	ParentFamilyList []string          `json:"parent_family_list"`
	NoteList         []string          `json:"note_list"`
	CitationList     []string          `json:"citation_list"`
	MediaList        []GrampsMediaRef  `json:"media_list"`
	AttributeList    []GrampsAttribute `json:"attribute_list"`
	BirthRefIndex    int               `json:"birth_ref_index"`
	DeathRefIndex    int               `json:"death_ref_index"`
}

// GrampsMediaRef is a person's link to a media object.
type GrampsMediaRef struct {
	Ref string `json:"ref"`
}

type GrampsName struct {
	FirstName   string          `json:"first_name"`
	Nick        string          `json:"nick"`
	SurnameList []GrampsSurname `json:"surname_list"`
	Type        GrampsType      `json:"type"`
	NoteList    []string        `json:"note_list"`
}

type GrampsSurname struct {
	Surname string `json:"surname"`
}

type GrampsEventRef struct {
	Ref  string     `json:"ref"`
	Role GrampsRole `json:"role"`
}

type GrampsRole struct {
	Value int `json:"value"`
}

type GrampsAttribute struct {
	Type  GrampsAttrType `json:"type"`
	Value string         `json:"value"`
}

type GrampsAttrType struct {
	String string `json:"string"`
}

// GrampsEventJSON represents the JSON structure stored in Gramps event.json_data
type GrampsEventJSON struct {
	Handle       string     `json:"handle"`
	GrampsID     string     `json:"gramps_id"`
	Type         GrampsType `json:"type"`
	Date         GrampsDate `json:"date"`
	Place        string     `json:"place"`
	Description  string     `json:"description"`
	CitationList []string   `json:"citation_list"`
	NoteList     []string   `json:"note_list"`
}

type GrampsType struct {
	Value  int    `json:"value"`
	String string `json:"string"`
}

// GrampsDate is a Gramps date. Dateval is [day, month, year, slash], followed by
// a second [day, month, year, slash] for ranges and spans.
type GrampsDate struct {
	Dateval  []interface{} `json:"dateval"`
	Modifier int           `json:"modifier"`
	Quality  int           `json:"quality"`
	Text     string        `json:"text"`
}

// GrampsFamilyJSON represents the JSON structure stored in Gramps family.json_data
type GrampsFamilyJSON struct {
	Handle       string           `json:"handle"`
	GrampsID     string           `json:"gramps_id"`
	FatherHandle string           `json:"father_handle"`
	MotherHandle string           `json:"mother_handle"`
	ChildRefList []GrampsChildRef `json:"child_ref_list"`
	EventRefList []GrampsEventRef `json:"event_ref_list"`
}

type GrampsChildRef struct {
	Ref string `json:"ref"`
}

// Gramps event type numbers used here (from gramps.gen.lib.eventtype).
const (
	grampsEventMarriage = 1
	grampsEventDivorce  = 7
	grampsEventBirth    = 12
	grampsEventDeath    = 13
)

// grampsEventNames maps Gramps standard event types to the app's life event
// names. Marriage and divorce are family events (kept on the relationship), birth
// and death are kept on the person, and "number of marriages" is not an event.
var grampsEventNames = map[int]string{
	11: "Adoption", 14: "Adult Christening", 15: "Baptism", 16: "Bar Mitzvah", 17: "Bas Mitzvah",
	18: "Blessing", 19: "Burial", 20: "Cause of Death", 21: "Census", 22: "Christening",
	23: "Confirmation", 24: "Cremation", 25: "Degree", 26: "Education", 27: "Elected",
	28: "Emigration", 29: "First Communion", 30: "Immigration", 31: "Graduation",
	32: "Medical Information", 33: "Military Service", 34: "Naturalization", 35: "Nobility Title",
	37: "Occupation", 38: "Ordination", 39: "Probate", 40: "Property", 41: "Religion",
	42: "Residence", 43: "Retirement", 44: "Will",
}

// grampsIgnoredCustomEvents are marker tags other programs wrote that carry no
// information of their own (Family Tree Maker's "LVG" = living).
var grampsIgnoredCustomEvents = map[string]bool{"LVG": true}

// GrampsOptions are the choices for importing a Gramps database.
type GrampsOptions struct {
	// MediaDir is an extra folder to look in for photos and documents. Gramps
	// stores only file names or paths, so the files themselves are found by
	// searching this folder, the media folder saved in the database, and the
	// folders around the database file.
	MediaDir string
}

// ImportGramps imports data from a Gramps SQLite database
func ImportGramps(grampsDBPath string, targetStore *store.Store) error {
	_, err := ImportGrampsWithOptions(grampsDBPath, targetStore, GrampsOptions{})
	return err
}

// grampsData is everything read from a Gramps database that more than one step needs.
type grampsData struct {
	events    map[string]*GrampsEventJSON
	places    map[string]string
	notes     map[string]string
	media     map[string]*grampsMedia
	sources   map[string]*store.Source
	citations map[string]*grampsCitation
}

type grampsMedia struct {
	Path, Title, Date string
}

type grampsCitation struct {
	SourceHandle string
	Page         string
	Confidence   string
	Notes        string
}

// ImportGrampsWithOptions imports a Gramps SQLite database and reports what it
// brought across.
func ImportGrampsWithOptions(grampsDBPath string, targetStore *store.Store, opts GrampsOptions) (*ImportReport, error) {
	grampsDB, err := sql.Open("sqlite", grampsDBPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open Gramps database: %w", err)
	}
	defer grampsDB.Close()

	d := &grampsData{
		events: map[string]*GrampsEventJSON{}, places: map[string]string{}, notes: map[string]string{},
		media: map[string]*grampsMedia{}, sources: map[string]*store.Source{}, citations: map[string]*grampsCitation{},
	}
	steps := []struct {
		name string
		fn   func() error
	}{
		{"places", func() error { return loadGrampsPlaces(grampsDB, d.places) }},
		{"events", func() error { return loadGrampsEvents(grampsDB, d.events) }},
		{"notes", func() error { return loadGrampsNotes(grampsDB, d.notes) }},
		{"media", func() error { return loadGrampsMedia(grampsDB, d.media) }},
		{"sources", func() error { return loadGrampsSources(grampsDB, d) }},
		{"citations", func() error { return loadGrampsCitations(grampsDB, d) }},
	}
	for _, st := range steps {
		if err := st.fn(); err != nil {
			return nil, fmt.Errorf("failed to load %s: %w", st.name, err)
		}
	}

	handleToPersonID := make(map[string]int64)
	extras := &ParsedGedcom{Sources: d.sources, MediaDirs: grampsMediaDirs(grampsDB, grampsDBPath, opts)}
	if err := importGrampsPeople(grampsDB, targetStore, handleToPersonID, d, extras); err != nil {
		return nil, fmt.Errorf("failed to import people: %w", err)
	}
	if err := importGrampsFamilies(grampsDB, targetStore, handleToPersonID, d.events, d.places); err != nil {
		return nil, fmt.Errorf("failed to import families: %w", err)
	}

	// Life events, sources, citations, alternate names and photos
	var journal extrasJournal
	n, err := writeExtras(targetStore, extras, handleToPersonID, nil, &journal)
	if err != nil {
		return nil, fmt.Errorf("failed to import events, sources and media: %w", err)
	}

	log.Printf("Gramps import complete: %d people imported", len(handleToPersonID))
	return &ImportReport{
		People: len(handleToPersonID), Events: n.Events, Media: n.Media,
		Sources: n.Sources, Citations: n.Citations, MissingMedia: n.MissingMedia,
	}, nil
}

// CheckGrampsMedia looks at the photos and documents a Gramps database refers to
// and reports how many there are and which cannot be found in the usual places
// (the folder in opts, the media folder saved in the database, the database's own
// folder and the one above it). It lets the caller ask for a media folder only
// when one is actually needed. Each missing file is listed once.
func CheckGrampsMedia(grampsDBPath string, opts GrampsOptions) (total int, missing []string, err error) {
	db, err := sql.Open("sqlite", grampsDBPath)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to open Gramps database: %w", err)
	}
	defer db.Close()

	media := map[string]*grampsMedia{}
	if err := loadGrampsMedia(db, media); err != nil {
		return 0, nil, err
	}
	dirs := grampsMediaDirs(db, grampsDBPath, opts)
	seen := map[string]bool{}
	for _, m := range media {
		total++
		found := false
		for _, dir := range dirs {
			if locateMediaFile(dir, m.Path) != "" {
				found = true
				break
			}
		}
		if !found && !seen[m.Path] {
			seen[m.Path] = true
			missing = append(missing, m.Path)
		}
	}
	sort.Strings(missing)
	return total, missing, nil
}

// grampsMediaDirs lists the folders searched for media files, most specific first.
func grampsMediaDirs(db *sql.DB, dbPath string, opts GrampsOptions) []string {
	var dirs []string
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" || strings.Contains(dir, "{") { // a placeholder such as {GRAMPS_RESOURCES}
			return
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	add(opts.MediaDir)

	// The media folder Gramps has saved for this tree
	var raw sql.NullString
	if err := db.QueryRow(`SELECT json_data FROM metadata WHERE setting = 'media-path'`).Scan(&raw); err == nil && raw.Valid {
		var v struct {
			Value string `json:"value"`
		}
		if json.Unmarshal([]byte(raw.String), &v) == nil {
			add(v.Value)
		}
	}
	dbDir := filepath.Dir(dbPath)
	add(dbDir)
	add(filepath.Dir(dbDir))
	return dirs
}

// loadGrampsPlaces reads every place and works out its full name ("Town, County,
// Country"). Gramps 5 and later may store only the town in each place and build the
// full name from its parents.
func loadGrampsPlaces(db *sql.DB, out map[string]string) error {
	type place struct {
		title, name, parent string
	}
	places := map[string]place{}
	rows, err := db.Query("SELECT handle, json_data FROM place")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var handle, jsonData string
		if err := rows.Scan(&handle, &jsonData); err != nil {
			continue
		}
		var pj struct {
			Title string `json:"title"`
			Name  struct {
				Value string `json:"value"`
			} `json:"name"`
			PlaceRefList []struct {
				Ref string `json:"ref"`
			} `json:"placeref_list"`
		}
		if json.Unmarshal([]byte(jsonData), &pj) != nil {
			continue
		}
		p := place{title: strings.TrimSpace(pj.Title), name: strings.TrimSpace(pj.Name.Value)}
		if len(pj.PlaceRefList) > 0 {
			p.parent = pj.PlaceRefList[0].Ref
		}
		places[handle] = p
	}
	var full func(h string, depth int) string
	full = func(h string, depth int) string {
		p, ok := places[h]
		if !ok || depth > 10 {
			return ""
		}
		if p.title != "" {
			return p.title
		}
		if parent := full(p.parent, depth+1); parent != "" && p.name != "" {
			return p.name + ", " + parent
		}
		return p.name
	}
	for h := range places {
		if name := full(h, 0); name != "" {
			out[h] = name
		}
	}
	log.Printf("Loaded %d places", len(out))
	return rows.Err()
}

// loadGrampsEvents loads all events from Gramps database into memory
func loadGrampsEvents(db *sql.DB, out map[string]*GrampsEventJSON) error {
	rows, err := db.Query("SELECT handle, json_data FROM event")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var handle, jsonData string
		if err := rows.Scan(&handle, &jsonData); err != nil {
			log.Printf("Warning: failed to scan event: %v", err)
			continue
		}
		var event GrampsEventJSON
		if err := json.Unmarshal([]byte(jsonData), &event); err != nil {
			log.Printf("Warning: failed to parse event JSON for handle %s: %v", handle, err)
			continue
		}
		out[handle] = &event
	}
	log.Printf("Loaded %d events", len(out))
	return rows.Err()
}

// grampsNoteText extracts the text of a Gramps note. Older databases store it as a
// plain string; Gramps 5 and later store a styled-text object holding the string.
func grampsNoteText(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]interface{}:
		if s, ok := t["string"].(string); ok {
			return s
		}
	}
	return ""
}

// loadGrampsNotes loads all notes from Gramps database into memory
func loadGrampsNotes(db *sql.DB, out map[string]string) error {
	rows, err := db.Query("SELECT handle, json_data FROM note")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var handle, jsonData string
		if err := rows.Scan(&handle, &jsonData); err != nil {
			log.Printf("Warning: failed to scan note: %v", err)
			continue
		}
		var noteData map[string]interface{}
		if err := json.Unmarshal([]byte(jsonData), &noteData); err != nil {
			log.Printf("Warning: failed to parse note JSON for handle %s: %v", handle, err)
			continue
		}
		if text := strings.TrimSpace(grampsNoteText(noteData["text"])); text != "" {
			out[handle] = text
		}
	}
	log.Printf("Loaded %d notes", len(out))
	return rows.Err()
}

// noteTexts joins the text of the given notes.
func (d *grampsData) noteTexts(handles []string) string {
	var parts []string
	for _, h := range handles {
		if t, ok := d.notes[h]; ok {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n\n")
}

// loadGrampsMedia loads the media objects (file path, title and date) into memory
func loadGrampsMedia(db *sql.DB, out map[string]*grampsMedia) error {
	rows, err := db.Query("SELECT handle, json_data FROM media")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var handle, jsonData string
		if err := rows.Scan(&handle, &jsonData); err != nil {
			continue
		}
		var mj struct {
			Path string     `json:"path"`
			Desc string     `json:"desc"`
			Date GrampsDate `json:"date"`
		}
		if json.Unmarshal([]byte(jsonData), &mj) != nil || strings.TrimSpace(mj.Path) == "" {
			continue
		}
		out[handle] = &grampsMedia{Path: mj.Path, Title: strings.TrimSpace(mj.Desc), Date: formatGrampsDate(mj.Date)}
	}
	log.Printf("Loaded %d media objects", len(out))
	return rows.Err()
}

// loadGrampsSources loads sources, with the name of the repository holding each.
func loadGrampsSources(db *sql.DB, d *grampsData) error {
	repos := map[string]string{}
	rrows, err := db.Query("SELECT handle, json_data FROM repository")
	if err != nil {
		return err
	}
	for rrows.Next() {
		var handle, jsonData string
		if rrows.Scan(&handle, &jsonData) != nil {
			continue
		}
		var rj struct {
			Name string `json:"name"`
		}
		if json.Unmarshal([]byte(jsonData), &rj) == nil {
			repos[handle] = strings.TrimSpace(rj.Name)
		}
	}
	rrows.Close()

	rows, err := db.Query("SELECT handle, json_data FROM source")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var handle, jsonData string
		if err := rows.Scan(&handle, &jsonData); err != nil {
			continue
		}
		var sj struct {
			Title       string   `json:"title"`
			Author      string   `json:"author"`
			Pubinfo     string   `json:"pubinfo"`
			NoteList    []string `json:"note_list"`
			RepoRefList []struct {
				Ref        string `json:"ref"`
				CallNumber string `json:"call_number"`
			} `json:"reporef_list"`
		}
		if json.Unmarshal([]byte(jsonData), &sj) != nil {
			continue
		}
		src := &store.Source{
			Title: strings.TrimSpace(sj.Title), Author: sj.Author, Publication: sj.Pubinfo,
			Notes: d.noteTexts(sj.NoteList), SourceType: "other",
		}
		if len(sj.RepoRefList) > 0 {
			src.Repository = repos[sj.RepoRefList[0].Ref]
			src.CallNumber = sj.RepoRefList[0].CallNumber
		}
		if src.Title == "" {
			src.Title = "Source " + handle
		}
		d.sources[handle] = src
	}
	log.Printf("Loaded %d sources", len(d.sources))
	return rows.Err()
}

// loadGrampsCitations loads citations (a source plus the page or detail cited).
func loadGrampsCitations(db *sql.DB, d *grampsData) error {
	rows, err := db.Query("SELECT handle, json_data FROM citation")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var handle, jsonData string
		if err := rows.Scan(&handle, &jsonData); err != nil {
			continue
		}
		var cj struct {
			SourceHandle string   `json:"source_handle"`
			Page         string   `json:"page"`
			Confidence   int      `json:"confidence"`
			NoteList     []string `json:"note_list"`
		}
		if json.Unmarshal([]byte(jsonData), &cj) != nil {
			continue
		}
		conf := "medium"
		switch {
		case cj.Confidence <= 1:
			conf = "low"
		case cj.Confidence >= 3:
			conf = "high"
		}
		d.citations[handle] = &grampsCitation{
			SourceHandle: cj.SourceHandle, Page: cj.Page, Confidence: conf, Notes: d.noteTexts(cj.NoteList),
		}
	}
	log.Printf("Loaded %d citations", len(d.citations))
	return rows.Err()
}

// parsedCitations turns Gramps citation handles into citations on a person.
func (d *grampsData) parsedCitations(handles []string, context string) []*ParsedCitation {
	var out []*ParsedCitation
	for _, h := range handles {
		c, ok := d.citations[h]
		if !ok {
			continue
		}
		if _, known := d.sources[c.SourceHandle]; !known {
			continue
		}
		out = append(out, &ParsedCitation{
			SourceXref: c.SourceHandle, Detail: c.Page, Confidence: c.Confidence,
			Notes: c.Notes, Context: context,
		})
	}
	return out
}

// grampsNameText joins the surnames of a Gramps name.
func grampsSurname(n GrampsName) string {
	var parts []string
	for _, s := range n.SurnameList {
		if t := strings.TrimSpace(s.Surname); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

// grampsNameType maps a Gramps name type (1 AKA, 2 Birth, 3 Married) to ours.
func grampsNameType(t GrampsType) string {
	switch t.Value {
	case 2:
		return "maiden"
	case 3:
		return "married"
	}
	return "other"
}

// importGrampsPeople imports all person records from Gramps. Alongside each
// person it records the life events, citations, alternate names and photos in
// extras, to be stored once every person exists.
func importGrampsPeople(db *sql.DB, targetStore *store.Store, handleToPersonID map[string]int64,
	d *grampsData, extras *ParsedGedcom) error {

	rows, err := db.Query("SELECT handle, given_name, surname, gender, json_data FROM person")
	if err != nil {
		return err
	}
	defer rows.Close()

	// People already in the database, to avoid importing the same person twice
	existing, err := targetStore.GetPeople()
	if err != nil {
		return err
	}
	dupKey := func(given, surname, birth string) string {
		return given + "\x00" + surname + "\x00" + birth
	}
	seen := map[string]int64{}
	for _, e := range existing {
		if e.BirthDate != "" {
			seen[dupKey(e.GivenName, e.Surname, e.BirthDate)] = e.ID
		}
	}

	imported, skipped := 0, 0
	for rows.Next() {
		var handle, givenName, surname, jsonData string
		var gender sql.NullInt64
		if err := rows.Scan(&handle, &givenName, &surname, &gender, &jsonData); err != nil {
			log.Printf("Warning: failed to scan person: %v", err)
			continue
		}
		var personData GrampsPersonJSON
		if err := json.Unmarshal([]byte(jsonData), &personData); err != nil {
			log.Printf("Warning: failed to parse person JSON for handle %s: %v", handle, err)
			continue
		}

		person := &store.Person{GivenName: givenName, Surname: surname, Gender: mapGrampsGender(gender)}
		parsed := &ParsedPerson{GedID: handle, Person: person}

		// Birth and death come from the person's designated birth and death events
		if i := personData.BirthRefIndex; i >= 0 && i < len(personData.EventRefList) {
			if ev, ok := d.events[personData.EventRefList[i].Ref]; ok {
				person.BirthDate = formatGrampsDate(ev.Date)
				person.BirthPlace = d.places[ev.Place]
			}
		}
		if i := personData.DeathRefIndex; i >= 0 && i < len(personData.EventRefList) {
			if ev, ok := d.events[personData.EventRefList[i].Ref]; ok {
				person.DeathDate = formatGrampsDate(ev.Date)
				person.DeathPlace = d.places[ev.Place]
				parsed.HasDeath = true
			}
		}
		person.IsLiving = inferLiving(parsed)

		for _, attr := range personData.AttributeList {
			if attr.Type.String == "_UID" {
				person.UID = attr.Value
				break
			}
		}
		person.Notes = d.noteTexts(personData.NoteList)

		// Every other event the person took part in (residence, burial, baptism...)
		for _, ref := range personData.EventRefList {
			if ref.Role.Value != 1 && ref.Role.Value != -1 {
				continue // a witness, clergy and so on rather than the person's own event
			}
			ev, ok := d.events[ref.Ref]
			if !ok {
				continue
			}
			var name string
			switch {
			case ev.Type.Value == 0:
				name = strings.TrimSpace(ev.Type.String)
				if name == "" || grampsIgnoredCustomEvents[name] {
					continue
				}
			default:
				name = grampsEventNames[ev.Type.Value]
				if name == "" {
					continue // birth, death, marriage, divorce and the like
				}
			}
			start, end := splitDatePeriod(formatGrampsDate(ev.Date))
			note := strings.TrimSpace(ev.Description)
			if t := d.noteTexts(ev.NoteList); t != "" {
				if note != "" {
					note += "\n"
				}
				note += t
			}
			parsed.Events = append(parsed.Events, &store.Event{
				Type: name, Date: start, DateEnd: end, Place: d.places[ev.Place], Note: note,
			})
			parsed.Citations = append(parsed.Citations, d.parsedCitations(ev.CitationList, name)...)
		}
		parsed.Citations = append(parsed.Citations, d.parsedCitations(personData.CitationList, "")...)

		// Alternate names and nickname
		for _, an := range personData.AlternateNames {
			parsed.AltNames = append(parsed.AltNames, store.AlternateName{
				NameType: grampsNameType(an.Type), GivenName: strings.TrimSpace(an.FirstName),
				Surname: grampsSurname(an), Notes: d.noteTexts(an.NoteList),
			})
		}
		if nick := strings.TrimSpace(personData.PrimaryName.Nick); nick != "" {
			parsed.AltNames = append(parsed.AltNames, store.AlternateName{NameType: "nickname", GivenName: nick})
		}

		// Photos and documents
		for _, mr := range personData.MediaList {
			if m, ok := d.media[mr.Ref]; ok {
				parsed.Media = append(parsed.Media, &ParsedMedia{Files: []string{m.Path}, Title: m.Title, DateTaken: m.Date})
			}
		}

		// Skip a person who is already in the database
		if key := dupKey(person.GivenName, person.Surname, person.BirthDate); person.BirthDate != "" {
			if id, dup := seen[key]; dup {
				handleToPersonID[handle] = id
				extras.People = append(extras.People, parsed)
				skipped++
				continue
			}
		}
		if err := targetStore.CreatePerson(person); err != nil {
			log.Printf("Warning: failed to create person %s %s: %v", givenName, surname, err)
			continue
		}
		if person.BirthDate != "" {
			seen[dupKey(person.GivenName, person.Surname, person.BirthDate)] = person.ID
		}
		handleToPersonID[handle] = person.ID
		extras.People = append(extras.People, parsed)
		imported++
	}

	log.Printf("Imported %d people, skipped %d duplicates", imported, skipped)
	return rows.Err()
}

// importGrampsFamilies imports family relationships from Gramps
func importGrampsFamilies(db *sql.DB, targetStore *store.Store, handleToPersonID map[string]int64,
	handleToEventData map[string]*GrampsEventJSON, handleToPlaceData map[string]string) error {

	rows, err := db.Query("SELECT handle, father_handle, mother_handle, json_data FROM family")
	if err != nil {
		return err
	}
	defer rows.Close()

	spouseCount := 0
	childCount := 0

	for rows.Next() {
		var handle, jsonData string
		var fatherHandle, motherHandle sql.NullString
		if err := rows.Scan(&handle, &fatherHandle, &motherHandle, &jsonData); err != nil {
			log.Printf("Warning: failed to scan family: %v", err)
			continue
		}

		// Parse JSON for children and events
		var familyData GrampsFamilyJSON
		if err := json.Unmarshal([]byte(jsonData), &familyData); err != nil {
			log.Printf("Warning: failed to parse family JSON for handle %s: %v", handle, err)
			continue
		}

		// Create spouse relationship
		if fatherHandle.Valid && motherHandle.Valid {
			fatherID, fatherOK := handleToPersonID[fatherHandle.String]
			motherID, motherOK := handleToPersonID[motherHandle.String]

			if fatherOK && motherOK {
				// Marriage and divorce are family events, identified by their Gramps type number
				var marriageDate, marriagePlace, divorceDate string
				for _, eventRef := range familyData.EventRefList {
					event, ok := handleToEventData[eventRef.Ref]
					if !ok {
						continue
					}
					switch event.Type.Value {
					case grampsEventMarriage:
						if marriageDate == "" && marriagePlace == "" {
							marriageDate = formatGrampsDate(event.Date)
							marriagePlace = handleToPlaceData[event.Place]
						}
					case grampsEventDivorce:
						if divorceDate == "" {
							divorceDate = formatGrampsDate(event.Date)
						}
					}
				}

				// Create spouse relationship (bidirectional)
				rel1 := &store.Relationship{
					SubjectID:     fatherID,
					ObjectID:      motherID,
					Type:          "spouse",
					MarriageDate:  marriageDate,
					MarriagePlace: marriagePlace,
					DivorceDate:   divorceDate,
				}
				if divorceDate != "" {
					rel1.EndReason = "divorce"
				}
				if err := targetStore.CreateRelationship(rel1); err != nil {
					// Might be duplicate, that's OK
					log.Printf("Note: Relationship already exists (father->mother)")
				} else {
					spouseCount++
				}

				rel2 := &store.Relationship{
					SubjectID:     motherID,
					ObjectID:      fatherID,
					Type:          "spouse",
					MarriageDate:  marriageDate,
					MarriagePlace: marriagePlace,
					DivorceDate:   divorceDate,
				}
				if divorceDate != "" {
					rel2.EndReason = "divorce"
				}
				if err := targetStore.CreateRelationship(rel2); err != nil {
					log.Printf("Note: Relationship already exists (mother->father)")
				}
			}
		}

		// Create parent-child relationships
		for _, childRef := range familyData.ChildRefList {
			childID, childOK := handleToPersonID[childRef.Ref]
			if !childOK {
				continue
			}

			// Link child to father
			if fatherHandle.Valid {
				if fatherID, fatherOK := handleToPersonID[fatherHandle.String]; fatherOK {
					rel := &store.Relationship{
						SubjectID: fatherID,
						ObjectID:  childID,
						Type:      "child",
					}
					if err := targetStore.CreateRelationship(rel); err == nil {
						childCount++
					}

					// Reverse relationship (child -> parent)
					relReverse := &store.Relationship{
						SubjectID: childID,
						ObjectID:  fatherID,
						Type:      "parent",
					}
					targetStore.CreateRelationship(relReverse)
				}
			}

			// Link child to mother
			if motherHandle.Valid {
				if motherID, motherOK := handleToPersonID[motherHandle.String]; motherOK {
					rel := &store.Relationship{
						SubjectID: motherID,
						ObjectID:  childID,
						Type:      "child",
					}
					if err := targetStore.CreateRelationship(rel); err == nil {
						childCount++
					}

					// Reverse relationship (child -> parent)
					relReverse := &store.Relationship{
						SubjectID: childID,
						ObjectID:  motherID,
						Type:      "parent",
					}
					targetStore.CreateRelationship(relReverse)
				}
			}
		}
	}

	log.Printf("Created %d spouse relationships, %d parent-child relationships", spouseCount, childCount)
	return nil
}

// mapGrampsGender converts Gramps gender (0=Female, 1=Male, 2=Unknown) to the
// "M"/"F" the rest of the app uses; unknown stays blank.
func mapGrampsGender(gender sql.NullInt64) string {
	if !gender.Valid {
		return ""
	}
	switch gender.Int64 {
	case 0:
		return "F"
	case 1:
		return "M"
	}
	return ""
}

var gedcomMonths = []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}

// grampsDatePart formats one [day, month, year, slash] group of a Gramps date as a
// GEDCOM-style date ("3 DEC 1931", "DEC 1931" or "1931"); "" when there is no year.
func grampsDatePart(v []interface{}) string {
	if len(v) < 3 {
		return ""
	}
	num := func(x interface{}) int {
		f, _ := x.(float64)
		return int(f)
	}
	day, month, year := num(v[0]), num(v[1]), num(v[2])
	if year == 0 {
		return ""
	}
	switch {
	case month >= 1 && month <= 12 && day > 0:
		return fmt.Sprintf("%d %s %d", day, gedcomMonths[month-1], year)
	case month >= 1 && month <= 12:
		return fmt.Sprintf("%s %d", gedcomMonths[month-1], year)
	}
	return fmt.Sprintf("%d", year)
}

// formatGrampsDate converts a Gramps date to the GEDCOM-style text the rest of the
// app uses, e.g. "3 DEC 1931", "ABT 1850", "BET 1899 AND 1905" or "FROM 1914 TO 1918".
// Gramps stores [day, month, year, slash] (and a second group for ranges).
func formatGrampsDate(date GrampsDate) string {
	const (
		modBefore, modAfter, modAbout, modRange, modSpan, modTextOnly = 1, 2, 3, 4, 5, 6
	)
	if date.Modifier == modTextOnly {
		return strings.TrimSpace(date.Text)
	}
	first := grampsDatePart(date.Dateval)
	if first == "" {
		return strings.TrimSpace(date.Text)
	}
	var second string
	if len(date.Dateval) >= 8 {
		second = grampsDatePart(date.Dateval[4:8])
	}
	switch date.Modifier {
	case modBefore:
		return "BEF " + first
	case modAfter:
		return "AFT " + first
	case modAbout:
		return "ABT " + first
	case modRange:
		if second != "" {
			return "BET " + first + " AND " + second
		}
	case modSpan:
		if second != "" {
			return "FROM " + first + " TO " + second
		}
		return "FROM " + first
	}
	switch date.Quality {
	case 1:
		return "EST " + first
	case 2:
		return "CAL " + first
	}
	return first
}
