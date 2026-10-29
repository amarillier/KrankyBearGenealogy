package ui

import (
	"fmt"
	"os"
	"strings"

	"genealogy/store"
)

// Bulk date writing: apply one date to many selected photos (a batch of scans
// from a known time), and/or write the Date Taken the records already have into
// the photos' EXIF data. The decisions are pure functions so what the dialog
// promises ("12 records, 8 photos, 3 copies") is exactly what is done.

// bulkDateOptions says what to do to every selected item.
type bulkDateOptions struct {
	SetDate      string // normalized date to put on every item; "" keeps each item's own date
	OnlyUndated  bool   // with SetDate: leave items that already have a date alone
	WriteEXIF    bool   // also write complete dates into JPEG EXIF data
	SaveCopies   bool   // linked JPEGs: save a dated copy beside the original (never modify it)
	RelinkCopies bool   // and point the record at that copy
}

// normalizeBulkDate checks a date typed by the user. stored is what goes into the
// Date Taken field; iso is the same date as YYYY-MM-DD when it is complete (and so
// can be written to EXIF), or "" for partial or qualified dates such as "1955",
// "Jun 1955" or "abt 1950".
func normalizeBulkDate(text string) (stored, iso string, err error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "", fmt.Errorf("enter a date")
	}
	if full, ok := fullISODate(text); ok {
		return full, full, nil
	}
	r := ParseGenealogyDate(text)
	if !r.Valid {
		return "", "", fmt.Errorf("%q is not a date I can read (try 1955, Jun 1955 or 1955-06-15)", text)
	}
	qualified := r.IsEstimated || r.IsBefore || r.IsAfter
	if !qualified && (r.Format == "Day Month Year" || r.Format == "DD Mon YYYY") {
		iso = r.Date.Format("2006-01-02")
		return iso, iso, nil
	}
	return text, "", nil
}

// bulkDecision is what will happen to one item.
type bulkDecision struct {
	Skip       bool
	SkipReason string
	NewDate    string // new Date Taken for the record ("" = unchanged)
	ISO        string // complete date for EXIF ("" = none)
	WriteEXIF  bool   // write into the stored photo
	SaveCopy   bool   // save a dated copy of the linked photo
	Note       string // why EXIF is not written, when it was asked for
}

// decideBulkDate works out what to do with m. It only needs the metadata fields.
func decideBulkDate(m *store.Media, o bulkDateOptions) bulkDecision {
	var d bulkDecision
	hasDate := strings.TrimSpace(m.DateTaken) != ""
	date := strings.TrimSpace(m.DateTaken)
	if o.SetDate != "" {
		if o.OnlyUndated && hasDate {
			return bulkDecision{Skip: true, SkipReason: "already has a date"}
		}
		date = o.SetDate
		if date != strings.TrimSpace(m.DateTaken) {
			d.NewDate = date
		}
	}
	if date == "" {
		return bulkDecision{Skip: true, SkipReason: "no date to write"}
	}

	if o.WriteEXIF {
		switch iso, complete := fullISODate(date); {
		case !isJPEGMedia(m):
			d.Note = "not a JPEG photo"
		case !complete:
			d.Note = "the date is not complete (EXIF needs a full date)"
		case m.IsExternal && !o.SaveCopies:
			d.Note = "linked file (copies are off)"
		case m.IsExternal:
			d.ISO, d.SaveCopy = iso, true
		default:
			d.ISO, d.WriteEXIF = iso, true
		}
	}
	if d.NewDate == "" && !d.WriteEXIF && !d.SaveCopy {
		d.Skip, d.SkipReason = true, "nothing to change"
	}
	return d
}

// bulkDatePlan counts what applying o to media would do.
type bulkDatePlan struct {
	Selected, Records, StoredPhotos, Copies, Skipped, NoEXIF int
}

func planBulkDates(media []store.Media, o bulkDateOptions) bulkDatePlan {
	p := bulkDatePlan{Selected: len(media)}
	for i := range media {
		d := decideBulkDate(&media[i], o)
		switch {
		case d.Skip:
			p.Skipped++
		default:
			if d.NewDate != "" {
				p.Records++
			}
			if d.WriteEXIF {
				p.StoredPhotos++
			}
			if d.SaveCopy {
				p.Copies++
			}
			if o.WriteEXIF && d.Note != "" {
				p.NoEXIF++
			}
		}
	}
	return p
}

// bulkDateResult is what applyBulkDates did.
type bulkDateResult struct {
	RecordsUpdated, StoredWritten, CopiesSaved, Skipped, Relinked int
	Copies                                                        []string // paths of the dated copies made
	Failures                                                      []string // the first few problems
	FailureCount                                                  int
}

// applyBulkDates applies o to the media with the given IDs. One item failing never
// stops the others; failures are listed in the result. report is called before each item.
func applyBulkDates(s *store.Store, ids []int64, o bulkDateOptions, report func(done int, msg string)) bulkDateResult {
	var res bulkDateResult
	fail := func(title string, err error) {
		res.FailureCount++
		if len(res.Failures) < 8 {
			res.Failures = append(res.Failures, fmt.Sprintf("%s: %s", title, exifWriteMessage(err)))
		}
	}
	for i, id := range ids {
		m, err := s.GetMediaByID(id)
		if err != nil {
			fail(fmt.Sprintf("item %d", id), err)
			continue
		}
		report(i, fmt.Sprintf("%d of %d: %s", i+1, len(ids), m.Title))
		d := decideBulkDate(m, o)
		if d.Skip {
			res.Skipped++
			continue
		}

		fullRewrite := false // the stored photo or the file link changed, not just the date
		if d.NewDate != "" {
			m.DateTaken = d.NewDate
		}
		if d.WriteEXIF {
			if err := writeDateIntoStoredPhoto(m, d.ISO); err != nil {
				fail(m.Title, err)
			} else {
				fullRewrite = true
				res.StoredWritten++
			}
		}
		if d.SaveCopy {
			dst := datedCopyPath(m.ExternalPath)
			if err := writeDatedCopy(m.ExternalPath, dst, d.ISO); err != nil {
				fail(m.Title, err)
			} else {
				res.CopiesSaved++
				res.Copies = append(res.Copies, dst)
				if o.RelinkCopies {
					m.ExternalPath = dst
					if info, statErr := os.Stat(dst); statErr == nil {
						m.FileSize = info.Size()
					}
					fullRewrite = true
					res.Relinked++
				}
			}
		}

		switch {
		case fullRewrite:
			if err := s.UpdateMedia(m); err != nil {
				fail(m.Title, err)
				continue
			}
			res.RecordsUpdated++
		case d.NewDate != "":
			if err := s.SetMediaDateTaken(m.ID, m.DateTaken); err != nil {
				fail(m.Title, err)
				continue
			}
			res.RecordsUpdated++
		}
	}
	report(len(ids), "Done")
	return res
}
