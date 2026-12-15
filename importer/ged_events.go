package importer

import (
	"regexp"
	"strings"
)

// Life events are stored with a free-text type ("Residence", "Occupation", ...).
// GEDCOM has standard tags for many of them; anything else travels as a generic
// "EVEN" event whose TYPE holds the app's own name.

// gedEventTypes maps a GEDCOM individual event/attribute tag to the app's event
// type name. Birth, death, marriage and divorce are not here: they live on the
// person and the relationship, not in the life events list.
var gedEventTypes = map[string]string{
	"ADOP": "Adoption",
	"BAPM": "Baptism",
	"BARM": "Bar Mitzvah",
	"BASM": "Bas Mitzvah",
	"BLES": "Blessing",
	"BURI": "Burial",
	"CENS": "Census",
	"CHR":  "Christening",
	"CHRA": "Adult Christening",
	"CONF": "Confirmation",
	"CREM": "Cremation",
	"EDUC": "Education",
	"EMIG": "Emigration",
	"FCOM": "First Communion",
	"GRAD": "Graduation",
	"IMMI": "Immigration",
	"NATI": "Nationality",
	"NATU": "Naturalization",
	"OCCU": "Occupation",
	"ORDN": "Ordination",
	"PROB": "Probate",
	"RELI": "Religion",
	"RESI": "Residence",
	"RETI": "Retirement",
	"WILL": "Will",
}

// gedGenericEventTags carry their own name in a TYPE line.
var gedGenericEventTags = map[string]bool{"EVEN": true, "FACT": true}

// gedAttributeTags hold their description on the tag line itself
// ("1 OCCU Farmer"), unlike events, which have DATE and PLAC beneath them.
var gedAttributeTags = map[string]bool{"OCCU": true, "EDUC": true, "RELI": true, "NATI": true}

// gedTagForType is the reverse of gedEventTypes, keyed by lower-case type name.
var gedTagForType = func() map[string]string {
	m := make(map[string]string, len(gedEventTypes)*2)
	for tag, name := range gedEventTypes {
		m[strings.ToLower(name)] = tag
		m[strings.ToLower(tag)] = tag // a type typed as the raw GEDCOM tag
	}
	return m
}()

// eventTypeForTag returns the app event type for a GEDCOM tag at the start of
// an individual event, and whether the tag is an event at all.
func eventTypeForTag(tag string) (typ string, ok bool) {
	if gedGenericEventTags[tag] {
		return "Other", true
	}
	typ, ok = gedEventTypes[tag]
	return typ, ok
}

// tagForEventType returns the GEDCOM tag to write for an app event type. For
// types with no standard tag it returns "EVEN" and generic is true.
func tagForEventType(typ string) (tag string, generic bool) {
	if t, ok := gedTagForType[strings.ToLower(strings.TrimSpace(typ))]; ok {
		return t, false
	}
	return "EVEN", true
}

var (
	dateFromToRe = regexp.MustCompile(`(?is)^\s*FROM\s+(.*?)\s+TO\s+(.*?)\s*$`)
	dateFromRe   = regexp.MustCompile(`(?is)^\s*FROM\s+(.*?)\s*$`)
	dateToRe     = regexp.MustCompile(`(?is)^\s*TO\s+(.*?)\s*$`)
)

// splitDatePeriod separates a GEDCOM date period ("FROM 1914 TO 1918") into the
// start and end dates the app stores separately. Any other date is returned as
// the start, unchanged.
func splitDatePeriod(d string) (start, end string) {
	if m := dateFromToRe.FindStringSubmatch(d); m != nil {
		return m[1], m[2]
	}
	if m := dateFromRe.FindStringSubmatch(d); m != nil {
		return m[1], ""
	}
	if m := dateToRe.FindStringSubmatch(d); m != nil {
		return "", m[1]
	}
	return strings.TrimSpace(d), ""
}

// joinDatePeriod is the reverse of splitDatePeriod.
func joinDatePeriod(start, end string) string {
	start, end = strings.TrimSpace(start), strings.TrimSpace(end)
	switch {
	case start != "" && end != "":
		return "FROM " + start + " TO " + end
	case end != "":
		return "TO " + end
	}
	return start
}
