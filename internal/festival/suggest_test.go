package festival

import "testing"

// baseCalendar: 2000.00 base, round to nearest 100.00, weekend = Sat+Sun,
// a long weekend is 3+ days, no plain-weekend uplift, 20% on a long weekend.
func baseCalendar() *Calendar {
	c := New()
	c.Settings.BaseRate = 200000
	c.Settings.RoundStep = 10000
	c.Settings.LongWeekendUpliftPct = 20
	c.Settings.LongWeekendMinDays = 3
	c.Settings.DefaultMinStay = 1
	return c
}

func mustPut(t *testing.T, c *Calendar, e Event) {
	t.Helper()
	if _, err := c.Put(e); err != nil {
		t.Fatalf("Put(%s): %v", e.Name, err)
	}
}

func dayOf(t *testing.T, p Plan, iso string) DaySuggestion {
	t.Helper()
	for _, d := range p.Days {
		if d.Date.String() == iso {
			return d
		}
	}
	t.Fatalf("plan has no day %s", iso)
	return DaySuggestion{}
}

// MISLEAD 2: overlapping events must take the single strongest uplift, never
// the sum, and must still show every reason.
func TestOverlapTakesStrongestNeverSum(t *testing.T) {
	c := baseCalendar()
	mustPut(t, c, Event{Name: "Fiesta", Kind: KindFestival, Start: MustParseDate("2027-01-15"), End: MustParseDate("2027-01-17"), UpliftPct: 50, MinStay: 2})
	mustPut(t, c, Event{Name: "Cultural week", Kind: KindFestival, Start: MustParseDate("2027-01-16"), End: MustParseDate("2027-01-20"), UpliftPct: 30})

	p, err := c.Suggest(MustParseDate("2027-01-14"), MustParseDate("2027-01-21"))
	if err != nil {
		t.Fatal(err)
	}
	d := dayOf(t, p, "2027-01-16") // both festivals cover this night
	if d.ChosenPct != 50 {
		t.Errorf("chosen = %d, want 50 (strongest, not 80 summed)", d.ChosenPct)
	}
	if len(d.Reasons) < 2 {
		t.Errorf("want both festivals listed as reasons, got %d", len(d.Reasons))
	}
	// 2000 + 50% = 3000.
	if d.Suggested != 300000 {
		t.Errorf("suggested = %d, want 300000", d.Suggested)
	}
}

// MISLEAD 6: a window is inclusive of its last day; a festival ending on the
// 17th is still a reason on the 17th, and not on the 18th.
func TestWindowInclusiveLastDay(t *testing.T) {
	c := baseCalendar()
	mustPut(t, c, Event{Name: "Fiesta", Kind: KindFestival, Start: MustParseDate("2027-01-15"), End: MustParseDate("2027-01-17"), UpliftPct: 50, MinStay: 2})
	p, err := c.Suggest(MustParseDate("2027-01-15"), MustParseDate("2027-01-18"))
	if err != nil {
		t.Fatal(err)
	}
	if dayOf(t, p, "2027-01-17").ChosenPct != 50 {
		t.Error("the last night of the window lost its uplift")
	}
	if dayOf(t, p, "2027-01-17").MinStay != 2 {
		t.Error("the last night lost its minimum stay")
	}
	if dayOf(t, p, "2027-01-18").ChosenPct != 0 {
		t.Error("the night after the window kept an uplift")
	}
}

// Long weekend: a holiday that bridges into the weekend makes a 3-day run; the
// run length is the suggested minimum stay, and only holidays — not festivals —
// count towards it.
func TestLongWeekendFromHoliday(t *testing.T) {
	c := baseCalendar()
	// 2027-01-01 is a Friday; Jan 1 (holiday) + Jan 2 (Sat) + Jan 3 (Sun) = 3 days.
	mustPut(t, c, Event{Name: "New Year", Kind: KindHoliday, Start: MustParseDate("2027-01-01"), End: MustParseDate("2027-01-01"), UpliftPct: 10})
	p, err := c.Suggest(MustParseDate("2027-01-01"), MustParseDate("2027-01-04"))
	if err != nil {
		t.Fatal(err)
	}
	jan1 := dayOf(t, p, "2027-01-01")
	if jan1.ChosenPct != 20 { // max(holiday 10, long weekend 20)
		t.Errorf("Jan 1 chosen = %d, want 20", jan1.ChosenPct)
	}
	if jan1.MinStay != 3 {
		t.Errorf("Jan 1 min stay = %d, want 3 (the run length)", jan1.MinStay)
	}
	// Monday Jan 4 is back to work: no long weekend.
	if dayOf(t, p, "2027-01-04").ChosenPct != 0 {
		t.Error("Monday should carry no uplift")
	}
}

func TestFestivalDoesNotMakeLongWeekend(t *testing.T) {
	c := baseCalendar()
	// A Friday festival (not a holiday) + Sat + Sun is only a 2-day non-working
	// run; the festival day is a busy working day, not a day off.
	mustPut(t, c, Event{Name: "Fiesta", Kind: KindFestival, Start: MustParseDate("2027-01-15"), End: MustParseDate("2027-01-15"), UpliftPct: 40})
	p, err := c.Suggest(MustParseDate("2027-01-15"), MustParseDate("2027-01-17"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range p.Days {
		for _, r := range d.Reasons {
			if r.Basis == BasisLongWeekend {
				t.Errorf("%s was wrongly called a long weekend", d.Date)
			}
		}
	}
}

// MISLEAD 4: an uplift smaller than the rounding step is eaten by rounding; the
// day must be flagged so "no change" is not read as "no demand".
func TestRoundingEatenIsFlagged(t *testing.T) {
	c := baseCalendar()
	c.Settings.RoundStep = 50000 // nearest 500.00
	mustPut(t, c, Event{Name: "Small day", Kind: KindFestival, Start: MustParseDate("2027-03-10"), End: MustParseDate("2027-03-10"), UpliftPct: 1})
	p, err := c.Suggest(MustParseDate("2027-03-10"), MustParseDate("2027-03-10"))
	if err != nil {
		t.Fatal(err)
	}
	d := dayOf(t, p, "2027-03-10")
	if d.Suggested != 200000 {
		t.Errorf("suggested = %d, want 200000 (rounded back to base)", d.Suggested)
	}
	if d.SuggestedExact != 202000 {
		t.Errorf("exact = %d, want 202000", d.SuggestedExact)
	}
	if !d.RoundingAtePct {
		t.Error("the day should be flagged: an uplift was chosen but rounding erased it")
	}
}

// MISLEAD 3 / trap 11: an empty calendar and a calendar whose events miss the
// range are different answers, and the plan says which.
func TestEmptyVersusUncovered(t *testing.T) {
	empty := baseCalendar()
	p, err := empty.Suggest(MustParseDate("2027-01-01"), MustParseDate("2027-01-05"))
	if err != nil {
		t.Fatal(err)
	}
	if p.EventsLoaded != 0 {
		t.Errorf("eventsLoaded = %d, want 0 for an empty calendar", p.EventsLoaded)
	}

	loaded := baseCalendar()
	mustPut(t, loaded, Event{Name: "Far off", Kind: KindFestival, Start: MustParseDate("2027-12-25"), End: MustParseDate("2027-12-26"), UpliftPct: 40})
	p, err = loaded.Suggest(MustParseDate("2027-01-01"), MustParseDate("2027-01-05"))
	if err != nil {
		t.Fatal(err)
	}
	if p.EventsLoaded != 1 {
		t.Errorf("eventsLoaded = %d, want 1", p.EventsLoaded)
	}
	if p.DaysWithUplift != 0 {
		t.Errorf("daysWithUplift = %d, want 0 (none cover January)", p.DaysWithUplift)
	}
}

func TestSuggestRejectsBadInput(t *testing.T) {
	c := baseCalendar()
	if _, err := c.Suggest(MustParseDate("2027-01-10"), MustParseDate("2027-01-05")); err == nil {
		t.Error("a reversed range should be refused")
	}
	if _, err := c.Suggest(MustParseDate("2027-01-01"), MustParseDate("2029-01-01")); err == nil {
		t.Error("an over-long range should be refused")
	}
	zero := baseCalendar()
	zero.Settings.BaseRate = 0
	if _, err := zero.Suggest(MustParseDate("2027-01-01"), MustParseDate("2027-01-02")); err == nil {
		t.Error("a zero base rate should be refused, not planned as all zeros")
	}
}

// MISLEAD (look-alikes): one festival typed two ways is caught.
func TestLookAlikes(t *testing.T) {
	c := baseCalendar()
	mustPut(t, c, Event{Name: "Sinulog", Kind: KindFestival, Start: MustParseDate("2027-01-15"), End: MustParseDate("2027-01-15"), UpliftPct: 40})
	mustPut(t, c, Event{Name: "sinulog ", Kind: KindFestival, Start: MustParseDate("2028-01-21"), End: MustParseDate("2028-01-21"), UpliftPct: 40})
	la := c.LookAlikes()
	if len(la) != 1 {
		t.Fatalf("want 1 look-alike group, got %d", len(la))
	}
	if len(la[0].Names) != 2 {
		t.Errorf("want 2 spellings in the group, got %v", la[0].Names)
	}
}

func TestPutValidates(t *testing.T) {
	c := baseCalendar()
	bad := []Event{
		{Name: "", Kind: KindFestival, Start: MustParseDate("2027-01-01"), End: MustParseDate("2027-01-01")},
		{Name: "x", Kind: "party", Start: MustParseDate("2027-01-01"), End: MustParseDate("2027-01-01")},
		{Name: "x", Kind: KindFestival, Start: MustParseDate("2027-01-05"), End: MustParseDate("2027-01-01")}, // end before start
		{Name: "x", Kind: KindFestival, Start: MustParseDate("2027-01-01"), End: MustParseDate("2027-01-01"), UpliftPct: 9999},
	}
	for i, e := range bad {
		if _, err := c.Put(e); err == nil {
			t.Errorf("bad event %d was accepted", i)
		}
	}
}

// MISLEAD 1: a new calendar ships with no invented festival dates.
func TestNewCalendarIsEmpty(t *testing.T) {
	if len(New().Events) != 0 {
		t.Error("a new calendar must ship empty: festival dates are the owner's to enter")
	}
}
