package demo

import (
	"database/sql"
	"fmt"

	"genealogy/store"
)

// This file adds the life events, a second-cousin marriage and a few more
// marriages that make the map's journeys, animation and branch colours worth
// watching. Every step looks for what is already there first, so AddDemoExtras
// can be run on a freshly generated demo and also on an existing demo database
// (for example one that already has media attached) without duplicating anything.

// ExtrasReport says what AddDemoExtras added.
type ExtrasReport struct {
	People, Marriages, ParentLinks, Events, Places int
}

func (r ExtrasReport) String() string {
	return fmt.Sprintf("%d people, %d marriages, %d parent links, %d life events, %d map places",
		r.People, r.Marriages, r.ParentLinks, r.Events, r.Places)
}

// demoPlaces are the coordinates of the cities the demo uses, so its map works
// immediately and offline instead of waiting for the background geocoder.
var demoPlaces = []store.PlaceGeocode{
	{PlaceName: "Austin, Texas, USA", Latitude: 30.2711286, Longitude: -97.7436995, Country: "United States", StateProvince: "Texas", City: "Austin"},
	{PlaceName: "Atlanta, Georgia, USA", Latitude: 33.7544657, Longitude: -84.3898151, Country: "United States", StateProvince: "Georgia", City: "Atlanta"},
	{PlaceName: "Boston, Massachusetts, USA", Latitude: 42.3588336, Longitude: -71.0578303, Country: "United States", StateProvince: "Massachusetts", City: "Boston"},
	{PlaceName: "Boulder, Colorado, USA", Latitude: 40.0149856, Longitude: -105.270545, Country: "United States", StateProvince: "Colorado", City: "Boulder"},
	{PlaceName: "Chicago, Illinois, USA", Latitude: 41.8755616, Longitude: -87.6244212, Country: "United States", StateProvince: "Illinois", City: "Chicago"},
	{PlaceName: "Dallas, Texas, USA", Latitude: 32.7762719, Longitude: -96.7968559, Country: "United States", StateProvince: "Texas", City: "Dallas"},
	{PlaceName: "Denver, Colorado, USA", Latitude: 39.7392364, Longitude: -104.984862, Country: "United States", StateProvince: "Colorado", City: "Denver"},
	{PlaceName: "Houston, Texas, USA", Latitude: 29.7589382, Longitude: -95.3676974, Country: "United States", StateProvince: "Texas", City: "Houston"},
	{PlaceName: "New York, New York, USA", Latitude: 40.7127281, Longitude: -74.0060152, Country: "United States", StateProvince: "New York", City: "New York"},
	{PlaceName: "Philadelphia, Pennsylvania, USA", Latitude: 39.9527237, Longitude: -75.1635262, Country: "United States", StateProvince: "Pennsylvania", City: "Philadelphia"},
	{PlaceName: "Phoenix, Arizona, USA", Latitude: 33.4484367, Longitude: -112.074141, Country: "United States", StateProvince: "Arizona", City: "Phoenix"},
	{PlaceName: "Portland, Oregon, USA", Latitude: 45.5202471, Longitude: -122.674194, Country: "United States", StateProvince: "Oregon", City: "Portland"},
	{PlaceName: "Riga, Latvia", Latitude: 56.9493977, Longitude: 24.1051846, Country: "Latvija", City: "Rīga"},
	{PlaceName: "San Antonio, Texas, USA", Latitude: 29.4246002, Longitude: -98.4951405, Country: "United States", StateProvince: "Texas", City: "San Antonio"},
	{PlaceName: "San Francisco, California, USA", Latitude: 37.7879363, Longitude: -122.4075201, Country: "United States", StateProvince: "California", City: "San Francisco"},
	{PlaceName: "San Jose, California, USA", Latitude: 37.3361663, Longitude: -121.890591, Country: "United States", StateProvince: "California", City: "San Jose"},
	{PlaceName: "Seattle, Washington, USA", Latitude: 47.6038321, Longitude: -122.330062, Country: "United States", StateProvince: "Washington", City: "Seattle"},
}

// who identifies a person: given name, surname and birth date.
type who struct{ Given, Surname, Born string }

type newPerson struct {
	who
	Gender, DeathDate, DeathPlace, BirthPlace string
}

type marriage struct {
	A, B  who
	Date  string
	Place string
}

type demoEvent struct {
	Who             who
	Type, Date, End string
	Place, Note     string
}

// The Yelnats and Stone families join twice: Stanley III and Rebecca are second
// cousins, both great-grandchildren of Elya Yelnats's children. That makes
// Stanley IV (the focus person) descend from Elya along two branches, which is
// exactly what the map's "Color by Branch" shows in black.
var (
	elya     = who{"Elya", "Yelnats", "12 Aug 1850"}
	sarahM   = who{"Sarah", "Miller", "22 Apr 1855"}
	stanley1 = who{"Stanley I", "Yelnats", "05 Mar 1880"}
	maryOB   = who{"Mary", "O'Brien", "15 Jul 1882"}
	stanley2 = who{"Stanley II", "Yelnats", "28 Nov 1910"}
	stanley3 = who{"Stanley III", "Yelnats", "17 Apr 1955"}
	stanley4 = who{"Stanley IV", "Yelnats", "10 Jul 1985"}
	rebecca  = who{"Rebecca", "Stone", "08 Sep 1958"}
	ruth     = who{"Ruth", "Yelnats", "14 Jan 1883"}
	henry    = who{"Henry", "Stone", "02 Oct 1878"}
	walter   = who{"Walter", "Stone", "11 May 1920"}
	edith    = who{"Edith", "Burke", "23 Feb 1923"}
	brandon  = who{"Brandon", "Harrison", "15 May 1978"}
	kayla    = who{"Kayla", "Nguyen", "09 Dec 1980"}
	ashley   = who{"Ashley", "Harrison", "22 Aug 1980"}
	marcus   = who{"Marcus", "Reed", "04 Jun 1978"}
)

var extraPeople = []newPerson{
	{ruth, "F", "09 Mar 1962", "Houston, Texas, USA", "New York, New York, USA"},
	{henry, "M", "17 Aug 1951", "Houston, Texas, USA", "Philadelphia, Pennsylvania, USA"},
	{walter, "M", "30 Jan 1999", "Houston, Texas, USA", "Houston, Texas, USA"},
	{edith, "F", "12 Nov 2008", "Houston, Texas, USA", "San Antonio, Texas, USA"},
	{kayla, "F", "", "", "Houston, Texas, USA"},
	{marcus, "M", "", "", "Atlanta, Georgia, USA"},
	{who{"Owen", "Harrison", "21 Apr 2009"}, "M", "", "", "Austin, Texas, USA"},
	{who{"Maya", "Reed", "14 Mar 2011"}, "F", "", "", "Atlanta, Georgia, USA"},
}

// parentLinks are (parent, child) pairs.
var extraParentLinks = [][2]who{
	{elya, ruth}, {sarahM, ruth},
	{henry, walter}, {ruth, walter},
	{walter, rebecca}, {edith, rebecca},
	{brandon, who{"Owen", "Harrison", "21 Apr 2009"}}, {kayla, who{"Owen", "Harrison", "21 Apr 2009"}},
	{ashley, who{"Maya", "Reed", "14 Mar 2011"}}, {marcus, who{"Maya", "Reed", "14 Mar 2011"}},
}

var extraMarriages = []marriage{
	{henry, ruth, "03 Jun 1906", "Philadelphia, Pennsylvania, USA"},
	{walter, edith, "19 Apr 1947", "Houston, Texas, USA"},
	{brandon, kayla, "11 Jun 2005", "Austin, Texas, USA"},
	{ashley, marcus, "27 Sep 2008", "Atlanta, Georgia, USA"},
}

var extraEvents = []demoEvent{
	// The Yelnats line: Riga, then Boston and New York, then west to Texas.
	{elya, "Occupation", "1870", "", "Riga, Latvia", "Pig breeder. The family's pig has been a topic of conversation ever since."},
	{elya, "Immigration", "14 May 1873", "", "Boston, Massachusetts, USA", "Arrived by steamship and settled in Boston."},
	{elya, "Naturalization", "1879", "", "Boston, Massachusetts, USA", ""},
	{elya, "Occupation", "1892", "", "New York, New York, USA", "Moved the family to New York and worked as a peddler."},
	{stanley1, "Occupation", "1902", "", "New York, New York, USA", "Clerk"},
	{stanley1, "Other", "1922", "", "Dallas, Texas, USA", "Moved west to Texas. Robbed on the road by the outlaw Kate Barlow, which he never lived down."},
	{stanley2, "Education", "1928", "", "Dallas, Texas, USA", "High school"},
	{stanley2, "Military Service", "1942", "1945", "San Antonio, Texas, USA", "Army"},
	{stanley2, "Occupation", "1948", "", "Austin, Texas, USA", "Well driller. Digging holes runs in the family."},
	{stanley3, "Education", "1973", "1977", "Houston, Texas, USA", "University"},
	{stanley3, "Occupation", "1980", "", "Austin, Texas, USA", "Inventor. Spent years trying to recycle old sneakers."},
	{rebecca, "Education", "1976", "1980", "Houston, Texas, USA", "Nursing school"},
	{rebecca, "Occupation", "1982", "", "Austin, Texas, USA", "Nurse"},
	{stanley4, "Other", "2000", "", "Austin, Texas, USA", "Spent a summer digging holes at a youth camp."},
	{stanley4, "Education", "2003", "2007", "Boulder, Colorado, USA", "University of Colorado"},
	{stanley4, "Occupation", "2008", "", "Houston, Texas, USA", "Land surveyor"},
	{stanley4, "Occupation", "2012", "", "Austin, Texas, USA", "Landscape contractor"},

	// The Stone line, which rejoins the Yelnats family through Ruth.
	{ruth, "Occupation", "1905", "", "New York, New York, USA", "Seamstress"},
	{henry, "Occupation", "1900", "", "Philadelphia, Pennsylvania, USA", "Printer"},
	{henry, "Military Service", "1917", "1919", "Chicago, Illinois, USA", "Navy"},
	{walter, "Military Service", "1942", "1945", "Seattle, Washington, USA", "Navy"},
	{walter, "Occupation", "1950", "", "Houston, Texas, USA", "Pharmacist"},

	// The Harrison line.
	{who{"Thomas", "Harrison", "15 Mar 1882"}, "Occupation", "1905", "", "Boston, Massachusetts, USA", "Founded Harrison & Co., a shipping business"},
	{who{"William", "Foster", "23 Nov 1880"}, "Occupation", "1902", "", "Chicago, Illinois, USA", "Meat packer"},
	{who{"Robert", "Harrison", "28 Sep 1905"}, "Occupation", "1930", "", "Chicago, Illinois, USA", "Insurance agent"},
	{who{"Robert", "Harrison", "28 Sep 1905"}, "Occupation", "1950", "", "Denver, Colorado, USA", "Opened his own agency"},
	{who{"Helen", "Campbell", "19 Oct 1912"}, "Occupation", "1935", "", "Portland, Oregon, USA", "Librarian"},
	{who{"James", "Harrison", "17 Jan 1930"}, "Military Service", "1951", "1953", "San Antonio, Texas, USA", "Air Force"},
	{who{"James", "Harrison", "17 Jan 1930"}, "Occupation", "1955", "", "Austin, Texas, USA", "Professor of engineering"},
	{who{"Patricia", "Rodriguez", "25 Aug 1932"}, "Occupation", "1955", "", "San Antonio, Texas, USA", "Elementary school teacher"},
	{who{"Michael John", "Harrison", "03 Mar 1955"}, "Education", "1973", "1977", "Austin, Texas, USA", "University"},
	{who{"Michael John", "Harrison", "03 Mar 1955"}, "Occupation", "1980", "", "Dallas, Texas, USA", "Software engineer"},
	{who{"Esther Ruth", "Harrison", "07 Nov 1988"}, "Education", "2006", "2010", "Boston, Massachusetts, USA", "University"},
	{who{"Esther Ruth", "Harrison", "07 Nov 1988"}, "Occupation", "2012", "", "Austin, Texas, USA", "Librarian and family genealogist"},
}

// AddDemoExtras adds the demo's life events, extra marriages and map places. It
// skips anything already present, so it is safe to run more than once.
func AddDemoExtras(s *store.Store) (ExtrasReport, error) {
	var rep ExtrasReport

	for _, pl := range demoPlaces {
		if existing, err := s.GetPlaceGeocode(pl.PlaceName); err == nil && existing != nil {
			continue
		}
		pg := pl
		pg.GeocodeStatus = "success"
		pg.Notes = "Demo place"
		if err := s.SavePlaceGeocode(&pg); err != nil {
			return rep, err
		}
		rep.Places++
	}

	people := map[who]*store.Person{}
	find := func(w who) (*store.Person, error) {
		if p, ok := people[w]; ok {
			return p, nil
		}
		var id int64
		err := s.DB.QueryRow(`SELECT id FROM persons WHERE given_name=? AND surname=? AND birth_date=? ORDER BY id LIMIT 1`,
			w.Given, w.Surname, w.Born).Scan(&id)
		if err == sql.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		p, err := s.GetPersonByID(id)
		if err != nil {
			return nil, err
		}
		people[w] = p
		return p, nil
	}
	need := func(w who) (*store.Person, error) {
		p, err := find(w)
		if err == nil && p == nil {
			err = fmt.Errorf("demo person %s %s (%s) not found", w.Given, w.Surname, w.Born)
		}
		return p, err
	}

	for _, np := range extraPeople {
		if p, err := find(np.who); err != nil {
			return rep, err
		} else if p != nil {
			continue
		}
		living := np.DeathDate == ""
		p := &store.Person{GivenName: np.Given, Surname: np.Surname, Gender: np.Gender, BirthDate: np.Born,
			BirthPlace: np.BirthPlace, DeathDate: np.DeathDate, DeathPlace: np.DeathPlace, IsLiving: living}
		if err := s.CreatePerson(p); err != nil {
			return rep, err
		}
		people[np.who] = p
		rep.People++
	}

	for _, link := range extraParentLinks {
		parent, err := need(link[0])
		if err != nil {
			return rep, err
		}
		child, err := need(link[1])
		if err != nil {
			return rep, err
		}
		kids, err := s.GetRelatedPeople(parent.ID, "child")
		if err != nil {
			return rep, err
		}
		linked := false
		for _, k := range kids {
			linked = linked || k.ID == child.ID
		}
		if linked {
			continue
		}
		if err := s.CreateRelationship(&store.Relationship{SubjectID: parent.ID, ObjectID: child.ID, Type: "child"}); err != nil {
			return rep, err
		}
		rep.ParentLinks++
	}

	for _, m := range extraMarriages {
		a, err := need(m.A)
		if err != nil {
			return rep, err
		}
		b, err := need(m.B)
		if err != nil {
			return rep, err
		}
		spouses, err := s.GetRelatedPeople(a.ID, "spouse")
		if err != nil {
			return rep, err
		}
		married := false
		for _, sp := range spouses {
			married = married || sp.ID == b.ID
		}
		if married {
			continue
		}
		if err := s.CreateRelationship(&store.Relationship{SubjectID: a.ID, ObjectID: b.ID, Type: "spouse",
			MarriageDate: m.Date, MarriagePlace: m.Place}); err != nil {
			return rep, err
		}
		rep.Marriages++
	}

	for _, ev := range extraEvents {
		p, err := need(ev.Who)
		if err != nil {
			return rep, err
		}
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE person_id=? AND type=? AND date=? AND place=?`,
			p.ID, ev.Type, ev.Date, ev.Place).Scan(&n); err != nil {
			return rep, err
		}
		if n > 0 {
			continue
		}
		if err := s.CreateEvent(&store.Event{PersonID: p.ID, Type: ev.Type, Date: ev.Date, DateEnd: ev.End, Place: ev.Place, Note: ev.Note}); err != nil {
			return rep, err
		}
		rep.Events++
	}
	return rep, nil
}
