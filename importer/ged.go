package importer

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"genealogy/store"
)

// MediaMode says what an export does with photos, documents and videos.
type MediaMode int

const (
	// MediaNone leaves media out of the file.
	MediaNone MediaMode = iota
	// MediaLinked refers to each file where it already is, by full path. Items
	// stored inside the database have no file, so they are written to the media
	// folder and referenced from there.
	MediaLinked
	// MediaCopied copies every file into a folder beside the GEDCOM file and uses
	// relative paths, so the file and folder can be zipped and moved together.
	MediaCopied
)

// ExportOptions are the choices for a GEDCOM export.
type ExportOptions struct {
	Media MediaMode
	// Zip also packs the GEDCOM file and its media folder into one .zip file
	// beside it. It is meant for MediaCopied, where every path is relative.
	Zip bool
}

// ExportReport says what an export wrote, so the caller can tell the user.
type ExportReport struct {
	People, Families, Events, Sources, Citations int
	MediaItems                                   int      // OBJE records written
	MediaFolder                                  string   // folder media files were written to ("" if none)
	MediaFilesWritten                            int      // files copied or extracted into MediaFolder
	MissingMedia                                 []string // linked files that could not be found on disk
	MediaFiles                                   []string // files in MediaFolder this export refers to, as relative paths
	ZipPath                                      string   // the .zip written when ExportOptions.Zip is set
}

// Export writes the whole database to a GEDCOM file.
func Export(path string, s *store.Store, opts ExportOptions) (*ExportReport, error) {
	people, err := s.GetPeople()
	if err != nil {
		return nil, err
	}
	return finishExport(path, opts, mustWrite(writeGedcom(path, s, people, nil, true, opts)))
}

// ExportBranch exports only a specific branch of the family tree starting from rootPersonID
// and including all descendants (children, grandchildren, etc.) and their spouses.
func ExportBranch(path string, s *store.Store, rootPersonID int64, opts ExportOptions) (*ExportReport, error) {
	// Get all descendants recursively
	descendantIDs := map[int64]bool{rootPersonID: true}
	collectDescendants(s, rootPersonID, descendantIDs)

	// Also include spouses of all descendants
	spouseIDs := map[int64]bool{}
	for personID := range descendantIDs {
		spouses, _ := s.GetSpouses(personID)
		for _, sp := range spouses {
			spouseIDs[sp.Person.ID] = true
		}
	}
	for spouseID := range spouseIDs {
		descendantIDs[spouseID] = true
	}

	allPeople, err := s.GetPeople()
	if err != nil {
		return nil, err
	}
	var people []store.Person
	for _, p := range allPeople {
		if descendantIDs[p.ID] {
			people = append(people, p)
		}
	}
	return finishExport(path, opts, mustWrite(writeGedcom(path, s, people, descendantIDs, false, opts)))
}

type exportResult struct {
	report *ExportReport
	err    error
}

func mustWrite(r *ExportReport, err error) exportResult { return exportResult{r, err} }

// finishExport creates the optional .zip once the GEDCOM file is written.
func finishExport(path string, opts ExportOptions, res exportResult) (*ExportReport, error) {
	if res.err != nil {
		return nil, res.err
	}
	if opts.Zip {
		zipPath, err := zipExport(path, res.report)
		if err != nil {
			return nil, fmt.Errorf("the GEDCOM file was written, but the zip could not be created: %w", err)
		}
		res.report.ZipPath = zipPath
	}
	return res.report, nil
}

// zipExport packs the GEDCOM file and the media files it refers to into a .zip
// file named after it, with the media in the same relative folder the GEDCOM
// file uses, so unpacking it anywhere gives a folder that imports correctly.
func zipExport(gedPath string, report *ExportReport) (string, error) {
	zipPath := strings.TrimSuffix(gedPath, filepath.Ext(gedPath)) + ".zip"
	out, err := os.Create(zipPath)
	if err != nil {
		return "", err
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	add := func(src, nameInZip string) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		w, err := zw.Create(nameInZip)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, in)
		return err
	}
	if err := add(gedPath, filepath.Base(gedPath)); err != nil {
		return "", err
	}
	for _, rel := range report.MediaFiles {
		if err := add(filepath.Join(filepath.Dir(gedPath), filepath.FromSlash(rel)), rel); err != nil {
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return zipPath, out.Close()
}

func min(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// gedLine is the longest value written on one line before it continues on a CONC line.
const gedLineLimit = 200

// gedText writes tag with a possibly multi-line, possibly long value. Line breaks
// become CONT lines and over-long lines are split with CONC, as GEDCOM requires.
// Nothing is written for empty text.
func gedText(w io.Writer, level int, tag, text string) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	for i, line := range strings.Split(text, "\n") {
		first := true
		for {
			chunk := line
			if len(chunk) > gedLineLimit {
				cut := gedLineLimit
				for cut > 0 && !isRuneStart(chunk[cut]) { // never split a multi-byte character
					cut--
				}
				chunk = line[:cut]
			}
			line = line[len(chunk):]

			switch {
			case i == 0 && first:
				writeGedLine(w, level, tag, chunk)
			case first:
				writeGedLine(w, level+1, "CONT", chunk)
			default:
				writeGedLine(w, level+1, "CONC", chunk)
			}
			first = false
			if line == "" {
				break
			}
		}
	}
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

func writeGedLine(w io.Writer, level int, tag, value string) {
	if value == "" {
		fmt.Fprintf(w, "%d %s\n", level, tag)
		return
	}
	fmt.Fprintf(w, "%d %s %s\n", level, tag, value)
}

// gedName formats a name as "Given /Surname/". The slashes are always written so a
// name with several given names and no surname is not misread as having a surname.
func gedName(given, surname string) string {
	return strings.TrimSpace(given) + " /" + strings.TrimSpace(surname) + "/"
}

// gedNameType is the GEDCOM TYPE written for an alternate name.
func gedNameType(nameType string) string {
	switch nameType {
	case "maiden", "married", "nickname", "spelling":
		return nameType
	}
	return "aka"
}

// writeGedcom writes people (and their families, events, sources, citations and
// media) to path. include restricts families and links to those people; nil means
// everyone. allSources also writes sources nobody cites.
func writeGedcom(path string, s *store.Store, people []store.Person, include map[int64]bool, allSources bool, opts ExportOptions) (*ExportReport, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	report := &ExportReport{}
	w := bufio.NewWriter(f)

	fmt.Fprintf(w, "0 HEAD\n")
	fmt.Fprintf(w, "1 SOUR KrankyBear Genealogy\n")
	fmt.Fprintf(w, "1 GEDC\n")
	fmt.Fprintf(w, "2 VERS 5.5.1\n")
	fmt.Fprintf(w, "2 FORM LINEAGE-LINKED\n")
	fmt.Fprintf(w, "1 CHAR UTF-8\n")

	// Map person id -> GEDCOM id @I1@ style
	gid := map[int64]string{}
	for i, p := range people {
		gid[p.ID] = fmt.Sprintf("I%d", i+1)
	}

	media := newMediaExporter(path, s, opts.Media, report)
	sources := newSourceExporter()

	for _, p := range people {
		fmt.Fprintf(w, "0 @%s@ INDI\n", gid[p.ID])
		report.People++

		fmt.Fprintf(w, "1 NAME %s\n", gedName(p.GivenName, p.Surname))

		// Alternate names (maiden, married, nickname...)
		alts, err := s.GetAlternateNames(p.ID)
		if err != nil {
			return nil, err
		}
		for _, a := range alts {
			if strings.TrimSpace(a.GivenName+a.Surname) == "" {
				continue
			}
			fmt.Fprintf(w, "1 NAME %s\n", gedName(a.GivenName, a.Surname))
			fmt.Fprintf(w, "2 TYPE %s\n", gedNameType(a.NameType))
			gedText(w, 2, "NOTE", a.Notes)
		}

		if p.Gender != "" {
			fmt.Fprintf(w, "1 SEX %s\n", p.Gender)
		}

		if p.BirthDate != "" || p.BirthPlace != "" {
			fmt.Fprintf(w, "1 BIRT\n")
			if p.BirthDate != "" {
				fmt.Fprintf(w, "2 DATE %s\n", p.BirthDate)
			}
			if p.BirthPlace != "" {
				fmt.Fprintf(w, "2 PLAC %s\n", p.BirthPlace)
			}
		}

		if p.DeathDate != "" || p.DeathPlace != "" {
			fmt.Fprintf(w, "1 DEAT\n")
			if p.DeathDate != "" {
				fmt.Fprintf(w, "2 DATE %s\n", p.DeathDate)
			}
			if p.DeathPlace != "" {
				fmt.Fprintf(w, "2 PLAC %s\n", p.DeathPlace)
			}
		} else if !p.IsLiving {
			fmt.Fprintf(w, "1 DEAT Y\n") // known to be dead, no details
		}

		// Life events (residences, occupations, immigration...)
		events, err := s.GetEvents(p.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range events {
			if writeGedEvent(w, e) {
				report.Events++
			}
		}

		if p.UID != "" {
			fmt.Fprintf(w, "1 UID %s\n", p.UID)
		}
		gedText(w, 1, "NOTE", p.Notes)

		// Source citations
		cites, err := s.GetCitationsForPerson(p.ID)
		if err != nil {
			return nil, err
		}
		for _, c := range cites {
			ref := sources.ref(c.SourceID)
			fmt.Fprintf(w, "1 SOUR @%s@\n", ref)
			if c.CitationDetail != "" {
				gedText(w, 2, "PAGE", c.CitationDetail)
			}
			switch c.Confidence {
			case "low":
				fmt.Fprintf(w, "2 QUAY 1\n")
			case "medium":
				fmt.Fprintf(w, "2 QUAY 2\n")
			case "high":
				fmt.Fprintf(w, "2 QUAY 3\n")
			}
			if strings.TrimSpace(c.Transcription) != "" {
				fmt.Fprintf(w, "2 DATA\n")
				gedText(w, 3, "TEXT", c.Transcription)
			}
			gedText(w, 2, "NOTE", c.Notes)
			report.Citations++
		}

		// Photos, documents and videos
		refs, err := media.refsForPerson(p.ID)
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			fmt.Fprintf(w, "1 OBJE @%s@\n", ref)
		}
	}

	// Build families from spouse relationships
	rels, err := s.GetRelationships()
	if err != nil {
		return nil, err
	}

	processedPairs := map[string]bool{}
	famIndex := 1

	for _, r := range rels {
		if r.Type != "spouse" {
			continue
		}
		// Only include this family if both partners are being exported
		if include != nil && (!include[r.SubjectID] || !include[r.ObjectID]) {
			continue
		}

		// Create a unique key for this pair (order-independent)
		pairKey := fmt.Sprintf("%d-%d", min(r.SubjectID, r.ObjectID), max(r.SubjectID, r.ObjectID))
		if processedPairs[pairKey] {
			continue
		}
		processedPairs[pairKey] = true

		fid := fmt.Sprintf("F%d", famIndex)
		famIndex++
		report.Families++

		fmt.Fprintf(w, "0 @%s@ FAM\n", fid)

		// Determine husband/wife by gender if possible
		person1, _ := s.GetPersonByID(r.SubjectID)
		person2, _ := s.GetPersonByID(r.ObjectID)

		if person1 != nil && person2 != nil {
			if person1.Gender == "M" {
				fmt.Fprintf(w, "1 HUSB @%s@\n", gid[r.SubjectID])
				fmt.Fprintf(w, "1 WIFE @%s@\n", gid[r.ObjectID])
			} else {
				fmt.Fprintf(w, "1 HUSB @%s@\n", gid[r.ObjectID])
				fmt.Fprintf(w, "1 WIFE @%s@\n", gid[r.SubjectID])
			}
		} else {
			// Fallback if we can't determine gender
			fmt.Fprintf(w, "1 HUSB @%s@\n", gid[r.SubjectID])
			fmt.Fprintf(w, "1 WIFE @%s@\n", gid[r.ObjectID])
		}

		if r.MarriageDate != "" || r.MarriagePlace != "" {
			fmt.Fprintf(w, "1 MARR\n")
			if r.MarriageDate != "" {
				fmt.Fprintf(w, "2 DATE %s\n", r.MarriageDate)
			}
			if r.MarriagePlace != "" {
				fmt.Fprintf(w, "2 PLAC %s\n", r.MarriagePlace)
			}
		}

		if r.DivorceDate != "" {
			fmt.Fprintf(w, "1 DIV\n")
			fmt.Fprintf(w, "2 DATE %s\n", r.DivorceDate)
		}

		// Find children of this couple
		for _, rr := range rels {
			if rr.Type == "child" && (rr.SubjectID == r.SubjectID || rr.SubjectID == r.ObjectID) {
				if include != nil && !include[rr.ObjectID] {
					continue
				}
				if childGID, ok := gid[rr.ObjectID]; ok {
					fmt.Fprintf(w, "1 CHIL @%s@\n", childGID)
				}
			}
		}
	}

	// Sources (and the repositories that hold them), media, then the trailer
	if allSources {
		all, err := s.GetAllSources()
		if err != nil {
			return nil, err
		}
		for _, src := range all {
			sources.ref(src.ID)
		}
	}
	if err := sources.write(w, s, report); err != nil {
		return nil, err
	}
	if err := media.write(w); err != nil {
		return nil, err
	}

	fmt.Fprintf(w, "0 TRLR\n")
	if err := w.Flush(); err != nil {
		return nil, err
	}
	return report, nil
}

// writeGedEvent writes one life event under the current INDI record. It reports
// whether anything was written (an event with nothing in it is skipped).
func writeGedEvent(w io.Writer, e store.Event) bool {
	if strings.TrimSpace(e.Date+e.DateEnd+e.Place+e.Note) == "" {
		return false
	}
	tag, generic := tagForEventType(e.Type)

	// An attribute such as an occupation keeps its description on the tag line.
	if gedAttributeTags[tag] && strings.TrimSpace(e.Note) != "" {
		gedText(w, 1, tag, e.Note)
	} else {
		fmt.Fprintf(w, "1 %s\n", tag)
		if generic {
			if t := strings.TrimSpace(e.Type); t != "" {
				fmt.Fprintf(w, "2 TYPE %s\n", t)
			}
		}
	}
	if date := joinDatePeriod(e.Date, e.DateEnd); date != "" {
		fmt.Fprintf(w, "2 DATE %s\n", date)
	}
	if e.Place != "" {
		fmt.Fprintf(w, "2 PLAC %s\n", e.Place)
	}
	if !(gedAttributeTags[tag] && strings.TrimSpace(e.Note) != "") {
		gedText(w, 2, "NOTE", e.Note)
	}
	return true
}

// sourceExporter numbers the sources that are cited (or exported regardless) and
// writes their records.
type sourceExporter struct {
	order []int64
	ids   map[int64]string
}

func newSourceExporter() *sourceExporter { return &sourceExporter{ids: map[int64]string{}} }

// ref returns the GEDCOM id of a source, allocating one the first time.
func (se *sourceExporter) ref(id int64) string {
	if g, ok := se.ids[id]; ok {
		return g
	}
	g := fmt.Sprintf("S%d", len(se.order)+1)
	se.ids[id] = g
	se.order = append(se.order, id)
	return g
}

func (se *sourceExporter) write(w io.Writer, s *store.Store, report *ExportReport) error {
	repos := map[string]string{} // repository name -> GEDCOM id
	var repoOrder []string
	var recs strings.Builder
	for _, id := range se.order {
		src, err := s.GetSourceByID(id)
		if err != nil {
			return fmt.Errorf("source %d: %w", id, err)
		}
		fmt.Fprintf(&recs, "0 @%s@ SOUR\n", se.ids[id])
		title := src.Title
		if strings.TrimSpace(title) == "" {
			title = "Untitled source"
		}
		gedText(&recs, 1, "TITL", title)
		gedText(&recs, 1, "AUTH", src.Author)
		gedText(&recs, 1, "PUBL", src.Publication)
		if repo := strings.TrimSpace(src.Repository); repo != "" {
			rid, ok := repos[repo]
			if !ok {
				rid = fmt.Sprintf("R%d", len(repoOrder)+1)
				repos[repo] = rid
				repoOrder = append(repoOrder, repo)
			}
			fmt.Fprintf(&recs, "1 REPO @%s@\n", rid)
			if src.CallNumber != "" {
				fmt.Fprintf(&recs, "2 CALN %s\n", src.CallNumber)
			}
		}
		if src.SourceType != "" && src.SourceType != "other" {
			fmt.Fprintf(&recs, "1 _TYPE %s\n", src.SourceType)
		}
		gedText(&recs, 1, "NOTE", src.Notes)
		report.Sources++
	}
	for _, repo := range repoOrder {
		fmt.Fprintf(w, "0 @%s@ REPO\n", repos[repo])
		gedText(w, 1, "NAME", repo)
	}
	_, err := io.WriteString(w, recs.String())
	return err
}

// mediaEntry is one OBJE record ready to be written.
type mediaEntry struct {
	gid, filePath, title, description, dateTaken, mediaType string
}

// mediaExporter decides how each photo, document or video is referenced and
// writes the files that need writing.
type mediaExporter struct {
	s      *store.Store
	mode   MediaMode
	report *ExportReport
	folder string // media folder (created on first use)

	entries []mediaEntry
	ids     map[int64]string // media id -> GEDCOM id ("" when it could not be exported)
	used    map[string]bool  // file names taken in the media folder (lower case)
}

func newMediaExporter(gedPath string, s *store.Store, mode MediaMode, report *ExportReport) *mediaExporter {
	base := strings.TrimSuffix(filepath.Base(gedPath), filepath.Ext(gedPath))
	return &mediaExporter{
		s: s, mode: mode, report: report,
		folder: filepath.Join(filepath.Dir(gedPath), base+"_media"),
		ids:    map[int64]string{}, used: map[string]bool{},
	}
}

// refsForPerson returns the GEDCOM ids of the media linked to a person, preparing
// each item the first time it is seen. Items that cannot be exported are left out.
func (me *mediaExporter) refsForPerson(personID int64) ([]string, error) {
	if me.mode == MediaNone {
		return nil, nil
	}
	items, err := me.s.GetMediaForPerson(personID)
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, m := range items {
		g, seen := me.ids[m.ID]
		if !seen {
			if g, err = me.prepare(m.ID); err != nil {
				return nil, err
			}
			me.ids[m.ID] = g
		}
		if g != "" {
			refs = append(refs, g)
		}
	}
	return refs, nil
}

// fileName picks a name for a media file inside the media folder that is not
// already taken by another item (or by an unrelated file already on disk).
func (me *mediaExporter) fileName(want string, size int64) string {
	ext := filepath.Ext(want)
	stem := strings.TrimSuffix(want, ext)
	for n := 1; ; n++ {
		name := want
		if n > 1 {
			name = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		if me.used[strings.ToLower(name)] {
			continue
		}
		// A file from an earlier export of the same size is reused rather than duplicated.
		if st, err := os.Stat(filepath.Join(me.folder, name)); err == nil && st.Size() != size {
			continue
		}
		me.used[strings.ToLower(name)] = true
		return name
	}
}

// place writes data into the media folder and returns its relative GEDCOM path.
func (me *mediaExporter) place(want string, data []byte) (string, error) {
	if err := os.MkdirAll(me.folder, 0o755); err != nil {
		return "", err
	}
	name := me.fileName(want, int64(len(data)))
	dst := filepath.Join(me.folder, name)
	if st, err := os.Stat(dst); err != nil || st.Size() != int64(len(data)) {
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return "", err
		}
		me.report.MediaFilesWritten++
	}
	me.report.MediaFolder = me.folder
	rel := filepath.ToSlash(filepath.Join(filepath.Base(me.folder), name))
	me.report.MediaFiles = append(me.report.MediaFiles, rel)
	return rel, nil
}

// prepare works out the file reference for one media item, writing the file into
// the media folder when needed. It returns "" for an item with nothing to export.
func (me *mediaExporter) prepare(id int64) (string, error) {
	m, err := me.s.GetMediaByID(id)
	if err != nil {
		return "", fmt.Errorf("media %d: %w", id, err)
	}

	var filePath string
	switch {
	case m.IsExternal && me.mode == MediaLinked:
		filePath = m.ExternalPath
		if !isRegularFile(filePath) {
			me.report.MissingMedia = append(me.report.MissingMedia, filePath)
		}
	case m.IsExternal: // MediaCopied
		data, readErr := os.ReadFile(m.ExternalPath)
		if readErr != nil {
			// Keep the reference to where the file was, so nothing is lost silently
			me.report.MissingMedia = append(me.report.MissingMedia, m.ExternalPath)
			filePath = m.ExternalPath
			break
		}
		if filePath, err = me.place(safeFileName(filepath.Base(m.ExternalPath)), data); err != nil {
			return "", err
		}
	default: // stored in the database: it only exists as a file once written out
		if len(m.FullImage) == 0 {
			me.report.MissingMedia = append(me.report.MissingMedia, mediaLabel(m)+" (no data stored)")
			return "", nil
		}
		ext := mimeExtensions[strings.ToLower(m.MimeType)]
		if ext == "" {
			ext = strings.ToLower(filepath.Ext(m.Title))
		}
		name := safeFileName(m.Title)
		if ext != "" && !strings.HasSuffix(strings.ToLower(name), ext) {
			name += ext
		}
		if filePath, err = me.place(name, m.FullImage); err != nil {
			return "", err
		}
	}

	gid := fmt.Sprintf("M%d", len(me.entries)+1)
	me.entries = append(me.entries, mediaEntry{
		gid: gid, filePath: filePath, title: m.Title, description: m.Description,
		dateTaken: m.DateTaken, mediaType: m.MediaType,
	})
	me.report.MediaItems++
	return gid, nil
}

// write emits the OBJE records for every item that was referenced.
func (me *mediaExporter) write(w io.Writer) error {
	for _, e := range me.entries {
		fmt.Fprintf(w, "0 @%s@ OBJE\n", e.gid)
		fmt.Fprintf(w, "1 FILE %s\n", e.filePath)
		if form := strings.TrimPrefix(strings.ToLower(filepath.Ext(e.filePath)), "."); form != "" {
			fmt.Fprintf(w, "2 FORM %s\n", form)
			fmt.Fprintf(w, "3 TYPE %s\n", gedcomMediaType(e.mediaType))
		}
		gedText(w, 2, "TITL", e.title)
		gedText(w, 1, "NOTE", e.description)
		if e.dateTaken != "" {
			fmt.Fprintf(w, "1 _DATE %s\n", e.dateTaken)
		}
	}
	return nil
}

func mediaLabel(m *store.Media) string {
	if m.Title != "" {
		return m.Title
	}
	return fmt.Sprintf("media %d", m.ID)
}

// collectDescendants recursively collects all descendant IDs
func collectDescendants(s *store.Store, personID int64, descendants map[int64]bool) {
	children, err := s.GetRelatedPeople(personID, "child")
	if err != nil {
		return
	}

	for _, child := range children {
		if !descendants[child.ID] {
			descendants[child.ID] = true
			// Recursively get their descendants
			collectDescendants(s, child.ID, descendants)
		}
	}
}
