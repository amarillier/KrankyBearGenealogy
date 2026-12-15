package importer

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"genealogy/internal/exifdate"
	"genealogy/store"
)

// extrasJournal records what writeExtras created so a failed merge can remove it.
type extrasJournal struct {
	sourceIDs, citationIDs, altNameIDs, eventIDs, mediaIDs []int64
}

func (j *extrasJournal) rollback(s *store.Store) {
	for _, id := range j.mediaIDs {
		_ = s.DeleteMedia(id)
	}
	for _, id := range j.eventIDs {
		_ = s.DeleteEvent(id)
	}
	for _, id := range j.citationIDs {
		_ = s.DeleteCitation(id)
	}
	for _, id := range j.altNameIDs {
		_ = s.DeleteAlternateName(id)
	}
	for _, id := range j.sourceIDs {
		_ = s.DeleteSource(id)
	}
}

// extrasCount is what writeExtras added.
type extrasCount struct {
	Sources, Citations, AltNames, Events, Media int
	// MissingMedia lists media files the GEDCOM file refers to that were not found.
	MissingMedia []string
}

func sameText(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// writeExtras stores the sources, citations and alternate names from parsed for
// every person in idMap (GEDCOM xref -> database ID). A source that matches an
// existing one by title and author is reused, and a citation or alternate name
// the person already has is skipped, so merging the same file twice adds nothing.
// For xrefs in nameAsAlt, the incoming primary name is also kept as an alternate
// name when it differs from the person's current name.
func writeExtras(s *store.Store, parsed *ParsedGedcom, idMap map[string]int64, nameAsAlt map[string]bool, j *extrasJournal) (extrasCount, error) {
	var n extrasCount
	mediaCache := map[string]int64{} // resolved file path -> media id already created in this run

	existingSources, err := s.GetAllSources()
	if err != nil {
		return n, err
	}
	sourceIDs := map[string]int64{} // GEDCOM xref or "inline:<title>" -> database source ID
	resolve := func(title string, build func() *store.Source) (int64, error) {
		for _, es := range existingSources {
			if sameText(es.Title, title) {
				if cand := build(); sameText(es.Author, cand.Author) {
					return es.ID, nil
				}
			}
		}
		src := build()
		if err := s.CreateSource(src); err != nil {
			return 0, err
		}
		j.sourceIDs = append(j.sourceIDs, src.ID)
		existingSources = append(existingSources, *src)
		n.Sources++
		return src.ID, nil
	}
	sourceFor := func(c *ParsedCitation) (int64, error) {
		key := "inline:" + strings.ToLower(c.InlineTitle)
		if c.SourceXref != "" {
			key = c.SourceXref
		}
		if id, ok := sourceIDs[key]; ok {
			return id, nil
		}
		var id int64
		var err error
		if c.SourceXref != "" {
			src, ok := parsed.Sources[c.SourceXref]
			if !ok {
				return 0, nil // dangling reference: nothing to cite
			}
			id, err = resolve(src.Title, func() *store.Source { cp := *src; return &cp })
		} else {
			id, err = resolve(c.InlineTitle, func() *store.Source {
				return &store.Source{Title: c.InlineTitle, SourceType: "other"}
			})
		}
		if err == nil {
			sourceIDs[key] = id
		}
		return id, err
	}

	for _, pp := range parsed.People {
		pid, ok := idMap[pp.GedID]
		if !ok {
			continue
		}
		wantAlt := nameAsAlt[pp.GedID]
		if len(pp.AltNames) == 0 && len(pp.Citations) == 0 && len(pp.Events) == 0 && len(pp.Media) == 0 && !wantAlt {
			continue
		}
		person, err := s.GetPersonByID(pid)
		if err != nil {
			return n, fmt.Errorf("person %s: %w", pp.GedID, err)
		}

		alts := append([]store.AlternateName(nil), pp.AltNames...)
		if wantAlt {
			alts = append(alts, store.AlternateName{NameType: "spelling",
				GivenName: pp.Person.GivenName, Surname: pp.Person.Surname,
				Notes: "Name in merged GEDCOM file"})
		}
		have, err := s.GetAlternateNames(pid)
		if err != nil {
			return n, err
		}
		for _, alt := range alts {
			if strings.TrimSpace(alt.GivenName+alt.Surname) == "" {
				continue
			}
			if sameText(alt.GivenName, person.GivenName) && sameText(alt.Surname, person.Surname) {
				continue
			}
			dup := false
			for _, h := range have {
				if sameText(h.GivenName, alt.GivenName) && sameText(h.Surname, alt.Surname) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			alt.PersonID = pid
			if err := s.CreateAlternateName(&alt); err != nil {
				return n, fmt.Errorf("alternate name for %s: %w", pp.GedID, err)
			}
			j.altNameIDs = append(j.altNameIDs, alt.ID)
			have = append(have, alt)
			n.AltNames++
		}

		if err := writeEvents(s, pp, pid, j, &n); err != nil {
			return n, err
		}
		if err := writeMedia(s, append([]string{parsed.BaseDir}, parsed.MediaDirs...), pp, pid, mediaCache, j, &n); err != nil {
			return n, err
		}

		if len(pp.Citations) == 0 {
			continue
		}
		haveCites, err := s.GetCitationsForPerson(pid)
		if err != nil {
			return n, err
		}
		for _, c := range pp.Citations {
			sid, err := sourceFor(c)
			if err != nil {
				return n, fmt.Errorf("source for %s: %w", pp.GedID, err)
			}
			if sid == 0 {
				continue
			}
			dup := false
			for _, h := range haveCites {
				if h.SourceID == sid && sameText(h.CitationDetail, c.Detail) && sameText(h.Transcription, c.Transcription) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			cit := &store.Citation{SourceID: sid, PersonID: pid, CitationDetail: c.Detail,
				Transcription: c.Transcription, Confidence: c.Confidence}
			cit.Notes = c.Notes
			if c.Context != "" {
				if cit.Notes != "" {
					cit.Notes += "\n"
				}
				cit.Notes += "Cited for: " + c.Context
			}
			if err := s.CreateCitation(cit); err != nil {
				return n, fmt.Errorf("citation for %s: %w", pp.GedID, err)
			}
			j.citationIDs = append(j.citationIDs, cit.ID)
			haveCites = append(haveCites, *cit)
			n.Citations++
		}
	}

	// Sources nobody cites still belong in the source library
	xrefs := make([]string, 0, len(parsed.Sources))
	for xref := range parsed.Sources {
		xrefs = append(xrefs, xref)
	}
	sort.Strings(xrefs)
	for _, xref := range xrefs {
		if _, done := sourceIDs[xref]; done {
			continue
		}
		src := parsed.Sources[xref]
		id, err := resolve(src.Title, func() *store.Source { cp := *src; return &cp })
		if err != nil {
			return n, fmt.Errorf("source %s: %w", xref, err)
		}
		sourceIDs[xref] = id
	}
	return n, nil
}

// writeEvents stores a person's life events, skipping any the person already has
// (same type, date and place) so merging the same file twice adds nothing.
func writeEvents(s *store.Store, pp *ParsedPerson, pid int64, j *extrasJournal, n *extrasCount) error {
	if len(pp.Events) == 0 {
		return nil
	}
	have, err := s.GetEvents(pid)
	if err != nil {
		return err
	}
	for _, ev := range pp.Events {
		if strings.TrimSpace(ev.Date+ev.DateEnd+ev.Place+ev.Note) == "" {
			continue // an empty tag such as "1 RESI" with nothing under it
		}
		dup := false
		for _, h := range have {
			if sameText(h.Type, ev.Type) && sameText(h.Date, ev.Date) && sameText(h.DateEnd, ev.DateEnd) && sameText(h.Place, ev.Place) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		e := *ev
		e.PersonID = pid
		if err := s.CreateEvent(&e); err != nil {
			return fmt.Errorf("life event for %s: %w", pp.GedID, err)
		}
		j.eventIDs = append(j.eventIDs, e.ID)
		have = append(have, e)
		n.Events++
	}
	return nil
}

// writeMedia reads each photo or document a person refers to and stores it in the
// database, linked to the person. Files that cannot be found are listed in
// n.MissingMedia. A file already linked to the person (same title and size) is
// skipped, and a file shared by several people is stored once.
func writeMedia(s *store.Store, dirs []string, pp *ParsedPerson, pid int64, cache map[string]int64, j *extrasJournal, n *extrasCount) error {
	if len(pp.Media) == 0 {
		return nil
	}
	have, err := s.GetMediaForPerson(pid)
	if err != nil {
		return err
	}
	for _, pm := range pp.Media {
		for _, ref := range pm.Files {
			path := ""
			for _, dir := range dirs {
				if path = locateMediaFile(dir, ref); path != "" {
					break
				}
			}
			if path == "" {
				n.addMissing(ref)
				continue
			}
			if id, ok := cache[path]; ok {
				if err := s.LinkMediaToPerson(id, pid); err != nil {
					return err
				}
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				n.addMissing(ref)
				continue
			}

			ext := strings.ToLower(filepath.Ext(path))
			title := pm.Title
			if strings.TrimSpace(title) == "" {
				title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			}
			dup := false
			for _, h := range have {
				if h.FileSize == int64(len(data)) && sameText(h.Title, title) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}

			m := &store.Media{
				Title: title, Description: pm.Description,
				MediaType: mediaTypeForExt(ext), MimeType: mimeForExt(ext),
				FullImage: data, FileSize: int64(len(data)), DateTaken: pm.DateTaken,
			}
			if m.MediaType == "image" {
				m.Thumbnail = makeThumbnail(data)
			}
			if m.DateTaken == "" && (ext == ".jpg" || ext == ".jpeg") {
				if d, ok := exifdate.DateTaken(data); ok {
					m.DateTaken = d
				}
			}
			if err := s.CreateMedia(m); err != nil {
				return fmt.Errorf("media %s: %w", ref, err)
			}
			j.mediaIDs = append(j.mediaIDs, m.ID)
			if err := s.LinkMediaToPerson(m.ID, pid); err != nil {
				return err
			}
			cache[path] = m.ID
			have = append(have, *m)
			n.Media++
		}
	}
	return nil
}

// addMissing records a media file that could not be found, once however many people use it.
func (n *extrasCount) addMissing(ref string) {
	for _, m := range n.MissingMedia {
		if m == ref {
			return
		}
	}
	n.MissingMedia = append(n.MissingMedia, ref)
}
