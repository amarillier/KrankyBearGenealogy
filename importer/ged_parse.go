package importer

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sync"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"genealogy/internal/dedupe"
	"genealogy/store"
)

// GEDCOM parsing is separate from writing to the database so a file can be
// read into memory and inspected (e.g. for merging) before anything is stored.

var indiRe = regexp.MustCompile(`^0\s+@([^@]+)@\s+INDI`)
var famRe = regexp.MustCompile(`^0\s+@([^@]+)@\s+FAM`)
var srcRe = regexp.MustCompile(`^0\s+@([^@]+)@\s+SOUR`)
var repoRe = regexp.MustCompile(`^0\s+@([^@]+)@\s+REPO`)
var objRe = regexp.MustCompile(`^0\s+@([^@]+)@\s+OBJE`)
var tagRe = regexp.MustCompile(`^(\d+)\s+([A-Z0-9_]+)\s*(.*)$`)

// ParsedPerson is an INDI record read from a GEDCOM file.
type ParsedPerson struct {
	GedID  string        // GEDCOM xref without the surrounding @ signs
	Person *store.Person // ID is zero until written to a store
	// HasDeath is true if the record has a DEAT tag, even with no date ("1 DEAT Y").
	HasDeath bool
	// AltNames are extra NAME/NICK records; PersonID is unset until stored.
	AltNames  []store.AlternateName
	Citations []*ParsedCitation
	// Events are the life events (residence, occupation, burial...) other than
	// birth and death; PersonID is unset until stored.
	Events []*store.Event
	// Media are the photos and documents attached to the person.
	Media []*ParsedMedia
}

// ParsedMedia is an OBJE record: one or more files with a title and description.
type ParsedMedia struct {
	Files       []string // FILE values exactly as written in the GEDCOM file
	Title       string
	Description string
	DateTaken   string
}

// ParsedCitation is a SOUR reference on a person. Either SourceXref points at a
// top-level source record, or InlineTitle holds a source written in place.
type ParsedCitation struct {
	SourceXref    string
	InlineTitle   string
	Detail        string // PAGE
	Transcription string // DATA/TEXT
	Confidence    string // low, medium or high, from QUAY
	Notes         string // NOTE under the citation
	Context       string // "Birth" or "Death" when cited on that event
}

// livingCutoffYears is how old a person with no death information can be and
// still be assumed living. It matches the Living Status Report's threshold.
const livingCutoffYears = 100

// now is the clock used to infer living status; tests replace it.
var now = time.Now

// inferLiving reports whether a person should be imported as living: no death
// information of any kind, and a known birth year within the cutoff. With no
// usable birth date there is nothing to go on, so the person is not marked living.
func inferLiving(pp *ParsedPerson) bool {
	p := pp.Person
	if pp.HasDeath || strings.TrimSpace(p.DeathDate) != "" || strings.TrimSpace(p.DeathPlace) != "" {
		return false
	}
	year := dedupe.ParseDate(p.BirthDate).Year
	if year == 0 {
		return false
	}
	return now().Year()-year < livingCutoffYears
}

// ParsedFamily is a FAM record read from a GEDCOM file. Husband, Wife and
// Children hold GEDCOM xrefs without the surrounding @ signs.
type ParsedFamily struct {
	GedID         string
	Husband       string
	Wife          string
	Children      []string
	MarriageDate  string
	MarriagePlace string
	DivorceDate   string
}

// ParsedGedcom is the in-memory content of a GEDCOM file, in file order.
type ParsedGedcom struct {
	People   []*ParsedPerson
	Families []*ParsedFamily
	// Sources are the top-level SOUR records keyed by xref.
	Sources map[string]*store.Source
	// BaseDir is the folder the file was read from, where media files are
	// looked for when their recorded path no longer exists.
	BaseDir string
	// MediaDirs are further folders to look in for media files.
	MediaDirs []string
	// Cleanup, when set, removes the temporary folder a zip was unpacked into. Call it
	// once the photos have been read (and also if the file is abandoned). Safe to call twice.
	Cleanup func()
}

// parseGedcomDate converts GEDCOM date format to a more readable format.
// GEDCOM uses: "DD MMM YYYY" (e.g., "3 DEC 1931")
// We'll keep it as is for maximum compatibility.
func parseGedcomDate(gedDate string) string {
	return strings.TrimSpace(gedDate)
}

// splitGedcomName splits a GEDCOM NAME value into given name and surname.
// The standard form is "Given /Surname/ Suffix"; names without slashes fall
// back to treating the last word as the surname.
func splitGedcomName(raw string) (given, surname string) {
	raw = strings.TrimSpace(raw)
	if open := strings.Index(raw, "/"); open >= 0 {
		rest := raw[open+1:]
		closeIdx := strings.Index(rest, "/")
		if closeIdx < 0 {
			closeIdx = len(rest)
		}
		surname = strings.TrimSpace(rest[:closeIdx])
		after := ""
		if closeIdx < len(rest) {
			after = rest[closeIdx+1:]
		}
		given = strings.Join(strings.Fields(raw[:open]+" "+after), " ")
		return given, surname
	}
	parts := strings.Fields(raw)
	if len(parts) > 1 {
		return strings.Join(parts[:len(parts)-1], " "), parts[len(parts)-1]
	}
	return strings.Join(parts, " "), ""
}

// altNameType maps a GEDCOM name TYPE to one of the app's alternate name types.
func altNameType(gedType string) string {
	switch strings.ToLower(strings.TrimSpace(gedType)) {
	case "maiden", "birth":
		return "maiden"
	case "married":
		return "married"
	case "nickname":
		return "nickname"
	case "spelling":
		return "spelling"
	}
	return "other"
}

// continuationValue returns the value of a CONC/CONT line, preserving any
// leading space beyond the single delimiter after the tag.
func continuationValue(line string) string {
	parts := strings.SplitN(line, " ", 3)
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

// ParseGedcom reads a GEDCOM file into memory without touching any database.
func ParseGedcom(path string) (*ParsedGedcom, error) {
	if IsGedcomZip(path) {
		ged, cleanup, err := extractGedcomZip(path)
		if err != nil {
			return nil, err
		}
		parsed, err := ParseGedcom(ged)
		if err != nil {
			cleanup()
			return nil, err
		}
		var once sync.Once
		parsed.Cleanup = func() { once.Do(cleanup) }
		return parsed, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	parsed, err := ParseGedcomReader(f)
	if err != nil {
		return nil, err
	}
	parsed.BaseDir = filepath.Dir(path)
	return parsed, nil
}

// ParseGedcomReader parses GEDCOM content from r.
func ParseGedcomReader(r io.Reader) (*ParsedGedcom, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	result := &ParsedGedcom{Sources: map[string]*store.Source{}}
	var currentIndi *ParsedPerson
	var currentFam *ParsedFamily
	var currentSrc *store.Source
	var srcLast *string // source field a following CONC/CONT line extends
	var nameSeen, lastWasNote bool
	var curCit *ParsedCitation
	citLevel := 0
	curAlt := -1 // index in the current person's AltNames of the NAME being read

	var curEvent *store.Event // life event being read under the current person
	curEventGeneric := false  // it is an EVEN/FACT, so a TYPE line names it
	var curObj *ParsedMedia   // OBJE being read (a record, or inline under a person)
	objLevel := 0
	var cont *string // field a following CONC/CONT line extends
	contLevel := 0
	var curRepo string               // xref of the REPO record being read
	repoNames := map[string]string{} // REPO xref -> name
	srcRepo := map[*store.Source]string{}
	type pendingMedia struct {
		person *ParsedPerson
		xref   string
	}
	var pending []pendingMedia
	mediaRecords := map[string]*ParsedMedia{}
	endOfRecord := func() {
		curEvent, curObj, cont, curRepo = nil, nil, nil, ""
	}

	// Track context for nested tags
	var inBirth, inDeath, inMarriage, inDivorce bool
	resetContext := func() {
		inBirth, inDeath, inMarriage, inDivorce = false, false, false, false
	}

	first := true
	for scanner.Scan() {
		line := scanner.Text()
		if first {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
			first = false
		}
		if strings.TrimSpace(line) == "" {
			continue
		}

		if m := indiRe.FindStringSubmatch(line); len(m) == 2 {
			currentIndi = &ParsedPerson{GedID: m[1], Person: &store.Person{}}
			result.People = append(result.People, currentIndi)
			currentFam, currentSrc = nil, nil
			nameSeen, lastWasNote, curCit, curAlt = false, false, nil, -1
			endOfRecord()
			resetContext()
			continue
		}

		if m := famRe.FindStringSubmatch(line); len(m) == 2 {
			currentFam = &ParsedFamily{GedID: m[1]}
			result.Families = append(result.Families, currentFam)
			currentIndi, currentSrc = nil, nil
			lastWasNote, curCit = false, nil
			endOfRecord()
			resetContext()
			continue
		}

		if m := srcRe.FindStringSubmatch(line); len(m) == 2 {
			currentSrc = &store.Source{SourceType: "other"}
			result.Sources[m[1]] = currentSrc
			currentIndi, currentFam, srcLast = nil, nil, nil
			lastWasNote, curCit = false, nil
			endOfRecord()
			resetContext()
			continue
		}

		if m := repoRe.FindStringSubmatch(line); len(m) == 2 {
			currentIndi, currentFam, currentSrc, srcLast = nil, nil, nil, nil
			lastWasNote, curCit = false, nil
			endOfRecord()
			resetContext()
			curRepo = m[1]
			continue
		}

		if m := objRe.FindStringSubmatch(line); len(m) == 2 {
			currentIndi, currentFam, currentSrc, srcLast = nil, nil, nil, nil
			lastWasNote, curCit = false, nil
			endOfRecord()
			resetContext()
			curObj, objLevel = &ParsedMedia{}, 0
			mediaRecords[m[1]] = curObj
			continue
		}

		// Any other level-0 record (HEAD, TRLR, NOTE, REPO...) ends the current one
		if strings.HasPrefix(line, "0 ") {
			currentIndi, currentFam, currentSrc, srcLast = nil, nil, nil, nil
			lastWasNote, curCit = false, nil
			endOfRecord()
			resetContext()
			continue
		}

		m := tagRe.FindStringSubmatch(line)
		if len(m) < 3 {
			continue
		}
		level := m[1]
		tag := m[2]
		rest := strings.TrimSpace(m[3])

		levelNum, _ := strconv.Atoi(level)
		if levelNum == 1 {
			curAlt = -1
			curEvent = nil
		}
		if curCit != nil && levelNum <= citLevel {
			curCit = nil
		}
		if curObj != nil && levelNum <= objLevel {
			curObj = nil
		}

		// A CONC/CONT line extends the text field read just before it.
		if tag == "CONC" || tag == "CONT" {
			if cont != nil && levelNum == contLevel {
				if tag == "CONT" {
					*cont += "\n"
				}
				*cont += continuationValue(line)
				continue
			}
		} else {
			cont = nil
		}
		appendText := func(dst *string, textLevel int) {
			if *dst != "" {
				*dst += "\n"
			}
			*dst += rest
			cont, contLevel = dst, textLevel+1
		}

		if currentRepo := curRepo; currentRepo != "" {
			if tag == "NAME" && levelNum == 1 {
				repoNames[currentRepo] = rest
			}
			continue
		}

		// Inside an OBJE record (or inline under a person): files, title, notes
		if curObj != nil {
			switch tag {
			case "FILE":
				if rest != "" {
					curObj.Files = append(curObj.Files, rest)
				}
			case "TITL":
				if curObj.Title == "" {
					curObj.Title = rest
					cont, contLevel = &curObj.Title, levelNum+1
				}
			case "NOTE":
				if levelNum == objLevel+1 && !(strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@")) {
					appendText(&curObj.Description, levelNum)
				}
			case "_DATE", "DATE":
				if levelNum == objLevel+1 && curObj.DateTaken == "" {
					curObj.DateTaken = rest
				}
			}
			continue
		}

		// Inside a life event: its type, date, place and note
		if curEvent != nil && currentIndi != nil && levelNum == 2 && tag != "SOUR" {
			switch tag {
			case "TYPE":
				if curEventGeneric && levelNum == 2 && rest != "" {
					curEvent.Type = rest
				}
			case "DATE":
				if levelNum == 2 {
					curEvent.Date, curEvent.DateEnd = splitDatePeriod(rest)
				}
			case "PLAC":
				if levelNum == 2 {
					curEvent.Place = rest
				}
			case "NOTE":
				if levelNum == 2 && !(strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@")) {
					appendText(&curEvent.Note, levelNum)
				}
			}
			continue
		}

		if currentSrc != nil {
			switch tag {
			case "TITL":
				currentSrc.Title, srcLast = rest, &currentSrc.Title
			case "ABBR":
				if currentSrc.Title == "" {
					currentSrc.Title = rest
				}
			case "REPO":
				if levelNum == 1 && rest != "" {
					if strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@") {
						srcRepo[currentSrc] = strings.Trim(rest, "@")
					} else {
						currentSrc.Repository = rest
					}
				}
			case "CALN":
				if levelNum == 2 {
					currentSrc.CallNumber = rest
				}
			case "_TYPE":
				if levelNum == 1 && rest != "" {
					currentSrc.SourceType = rest
				}
			case "AUTH":
				currentSrc.Author, srcLast = rest, &currentSrc.Author
			case "PUBL":
				currentSrc.Publication, srcLast = rest, &currentSrc.Publication
			case "NOTE":
				if levelNum == 1 && !(strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@")) {
					if currentSrc.Notes != "" {
						currentSrc.Notes += "\n"
					}
					currentSrc.Notes += rest
					srcLast = &currentSrc.Notes
				}
			case "CONC", "CONT":
				if srcLast != nil {
					if tag == "CONT" {
						*srcLast += "\n"
					}
					*srcLast += continuationValue(line)
				}
			}
		}

		if currentIndi != nil {
			p := currentIndi.Person

			// A level-1 event or attribute tag (residence, occupation, burial...) starts a life event.
			if levelNum == 1 {
				if typ, ok := eventTypeForTag(tag); ok {
					ev := &store.Event{Type: typ}
					curEvent, curEventGeneric = ev, gedGenericEventTags[tag]
					currentIndi.Events = append(currentIndi.Events, ev)
					// "1 OCCU Farmer": the description sits on the tag line
					if rest != "" && !strings.EqualFold(rest, "Y") && !(strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@")) {
						appendText(&ev.Note, levelNum)
					}
				}
			}

			switch tag {
			case "NAME":
				// Only the first NAME is the primary name; later ones are aliases
				if level == "1" && !nameSeen {
					nameSeen = true
					p.GivenName, p.Surname = splitGedcomName(m[3])
				} else if level == "1" {
					given, surname := splitGedcomName(m[3])
					currentIndi.AltNames = append(currentIndi.AltNames,
						store.AlternateName{NameType: "other", GivenName: given, Surname: surname})
					curAlt = len(currentIndi.AltNames) - 1
				}
			case "TYPE":
				if levelNum == 2 && curAlt >= 0 {
					currentIndi.AltNames[curAlt].NameType = altNameType(rest)
				}
			case "OBJE":
				if levelNum == 1 {
					if strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@") {
						pending = append(pending, pendingMedia{currentIndi, strings.Trim(rest, "@")})
					} else {
						curObj, objLevel = &ParsedMedia{}, 1
						currentIndi.Media = append(currentIndi.Media, curObj)
					}
				}
			case "NICK":
				if rest != "" && (levelNum == 1 || levelNum == 2) {
					currentIndi.AltNames = append(currentIndi.AltNames,
						store.AlternateName{NameType: "nickname", GivenName: rest})
				}
			case "SOUR":
				if levelNum == 1 || (levelNum == 2 && (inBirth || inDeath || curEvent != nil)) {
					c := &ParsedCitation{}
					if strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@") {
						c.SourceXref = strings.Trim(rest, "@")
					} else if rest != "" {
						c.InlineTitle = rest
					} else {
						break
					}
					if levelNum == 2 {
						switch {
						case curEvent != nil:
							c.Context = curEvent.Type
						case inBirth:
							c.Context = "Birth"
						default:
							c.Context = "Death"
						}
					}
					currentIndi.Citations = append(currentIndi.Citations, c)
					curCit, citLevel = c, levelNum
				}
			case "PAGE":
				if curCit != nil && levelNum == citLevel+1 {
					curCit.Detail = rest
				}
			case "QUAY":
				if curCit != nil && levelNum == citLevel+1 {
					curCit.Confidence = map[string]string{"0": "low", "1": "low", "2": "medium", "3": "high"}[rest]
				}
			case "TEXT":
				if curCit != nil && levelNum == citLevel+2 {
					appendText(&curCit.Transcription, levelNum)
				}
			case "SEX":
				if level == "1" {
					p.Gender = rest
				}
			case "UID", "_UID", "REFN":
				if level == "1" {
					p.UID = rest
				}
			case "NOTE":
				if curCit != nil && levelNum == citLevel+1 {
					if !(strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@")) {
						appendText(&curCit.Notes, levelNum)
					}
				} else if curAlt >= 0 && levelNum == 2 {
					if !(strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@")) {
						appendText(&currentIndi.AltNames[curAlt].Notes, levelNum)
					}
				} else if level == "1" && !(strings.HasPrefix(rest, "@") && strings.HasSuffix(rest, "@")) {
					if p.Notes != "" {
						p.Notes += "\n"
					}
					p.Notes += rest
					lastWasNote = true
				}
			case "CONC", "CONT":
				if lastWasNote && level == "2" {
					if tag == "CONT" {
						p.Notes += "\n"
					}
					p.Notes += continuationValue(line)
				}
			case "BIRT":
				inBirth, inDeath = true, false
			case "DEAT":
				inDeath, inBirth = true, false
				if level == "1" {
					currentIndi.HasDeath = true
				}
			case "DATE":
				if level == "2" {
					if inBirth {
						p.BirthDate = parseGedcomDate(rest)
					} else if inDeath {
						p.DeathDate = parseGedcomDate(rest)
					}
				}
			case "PLAC":
				if level == "2" {
					if inBirth {
						p.BirthPlace = rest
					} else if inDeath {
						p.DeathPlace = rest
					}
				}
			}
		}

		if currentFam != nil {
			switch tag {
			case "HUSB":
				currentFam.Husband = strings.Trim(rest, "@")
			case "WIFE":
				currentFam.Wife = strings.Trim(rest, "@")
			case "CHIL":
				currentFam.Children = append(currentFam.Children, strings.Trim(rest, "@"))
			case "MARR":
				inMarriage, inDivorce = true, false
			case "DIV":
				inDivorce, inMarriage = true, false
			case "DATE":
				if level == "2" {
					if inMarriage {
						currentFam.MarriageDate = parseGedcomDate(rest)
					} else if inDivorce {
						currentFam.DivorceDate = parseGedcomDate(rest)
					}
				}
			case "PLAC":
				if level == "2" && inMarriage {
					currentFam.MarriagePlace = rest
				}
			}
		}

		// Reset context flags when we hit a level 1 tag
		if level == "1" {
			if tag != "NOTE" {
				lastWasNote = false
			}
			if tag != "BIRT" && tag != "DEAT" && tag != "MARR" && tag != "DIV" {
				resetContext()
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	for _, pm := range pending {
		if m, ok := mediaRecords[pm.xref]; ok {
			pm.person.Media = append(pm.person.Media, m)
		}
	}
	for src, xref := range srcRepo {
		src.Repository = repoNames[xref]
	}
	for xref, src := range result.Sources {
		if strings.TrimSpace(src.Title) == "" {
			src.Title = "Source " + xref
		}
	}
	for _, pp := range result.People {
		pp.Person.IsLiving = inferLiving(pp)
	}
	return result, nil
}

// Import reads a GEDCOM file and populates the store with persons and relationships.
func Import(path string, s *store.Store) error {
	_, err := ImportWithReport(path, s)
	return err
}

// ImportReport says what a GEDCOM import stored beyond people and families.
type ImportReport struct {
	People, Events, Media, Sources, Citations int
	MissingMedia                              []string // media files the file refers to that were not found
}

// ImportWithReport is Import, also returning what was imported.
func ImportWithReport(path string, s *store.Store) (*ImportReport, error) {
	parsed, err := ParseGedcom(path)
	if err != nil {
		return nil, err
	}
	if parsed.Cleanup != nil {
		defer parsed.Cleanup()
	}
	_, extras, err := writeParsed(parsed, s)
	if err != nil {
		return nil, err
	}
	return &ImportReport{
		People: len(parsed.People), Events: extras.Events, Media: extras.Media,
		Sources: extras.Sources, Citations: extras.Citations, MissingMedia: extras.MissingMedia,
	}, nil
}

// writeParsed stores every person and family from parsed and returns the
// GEDCOM xref -> database person ID mapping.
func writeParsed(parsed *ParsedGedcom, s *store.Store) (map[string]int64, extrasCount, error) {
	idMap := map[string]int64{}
	for _, pp := range parsed.People {
		if err := s.CreatePerson(pp.Person); err != nil {
			return nil, extrasCount{}, fmt.Errorf("create person %s: %w", pp.GedID, err)
		}
		idMap[pp.GedID] = pp.Person.ID
	}

	var journal extrasJournal
	extras, err := writeExtras(s, parsed, idMap, nil, &journal)
	if err != nil {
		return nil, extras, err
	}

	for _, fam := range parsed.Families {
		if fam.Husband != "" && fam.Wife != "" {
			if h, ok := idMap[fam.Husband]; ok {
				if w, ok := idMap[fam.Wife]; ok {
					rel := &store.Relationship{
						SubjectID:     h,
						ObjectID:      w,
						Type:          "spouse",
						MarriageDate:  fam.MarriageDate,
						MarriagePlace: fam.MarriagePlace,
						DivorceDate:   fam.DivorceDate,
					}
					if fam.DivorceDate != "" {
						rel.EndReason = "divorce"
					}
					_ = s.CreateRelationship(rel)
				}
			}
		}

		for _, child := range fam.Children {
			childID, ok := idMap[child]
			if !ok {
				continue
			}
			for _, parent := range []string{fam.Husband, fam.Wife} {
				if parentID, ok := idMap[parent]; ok && parent != "" {
					_ = s.CreateRelationship(&store.Relationship{
						SubjectID: parentID,
						ObjectID:  childID,
						Type:      "child",
					})
				}
			}
		}
	}
	return idMap, extras, nil
}
