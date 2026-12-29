package festival

import (
	"bytes"
	"strings"
	"testing"
)

func TestCalendarCSVRoundTrips(t *testing.T) {
	c := New()
	mustPut(t, c, Event{Name: "Fiesta", Region: "Cebu", Kind: KindFestival, Start: MustParseDate("2027-01-15"), End: MustParseDate("2027-01-17"), UpliftPct: 50, MinStay: 2, Note: "patron saint"})
	mustPut(t, c, Event{Name: "New Year", Kind: KindHoliday, Start: MustParseDate("2027-01-01"), End: MustParseDate("2027-01-01"), UpliftPct: 10})

	var buf bytes.Buffer
	if err := WriteCalendarCSV(&buf, c); err != nil {
		t.Fatal(err)
	}
	back, warnings, err := ReadCalendarCSV(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	if len(back) != 2 {
		t.Fatalf("read %d events, want 2", len(back))
	}
	// Find the Fiesta and check its fields survived.
	var f Event
	for _, e := range back {
		if e.Name == "Fiesta" {
			f = e
		}
	}
	if f.Region != "Cebu" || f.Kind != KindFestival || f.UpliftPct != 50 || f.MinStay != 2 || f.Note != "patron saint" {
		t.Errorf("Fiesta did not round-trip: %+v", f)
	}
	if f.Start.String() != "2027-01-15" || f.End.String() != "2027-01-17" {
		t.Errorf("Fiesta dates wrong: %s to %s", f.Start, f.End)
	}
}

func TestReadCalendarColumnsInAnyOrder(t *testing.T) {
	in := "end,name,start,uplift_pct\n2027-01-17,Fiesta,2027-01-15,40\n"
	back, _, err := ReadCalendarCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 || back[0].Name != "Fiesta" || back[0].UpliftPct != 40 {
		t.Errorf("header-order import wrong: %+v", back)
	}
}

func TestReadCalendarSkipsBadRowWithWarning(t *testing.T) {
	in := "name,start,end,uplift_pct\n" +
		"Good,2027-01-15,2027-01-17,40\n" +
		"Backwards,2027-01-17,2027-01-15,40\n" + // end before start
		"BadDate,2027-02-30,2027-03-01,40\n"
	back, warnings, err := ReadCalendarCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 {
		t.Errorf("want 1 good event, got %d", len(back))
	}
	if len(warnings) != 2 {
		t.Errorf("want 2 warnings, got %d: %v", len(warnings), warnings)
	}
}

func TestReadCalendarRefusesUnusable(t *testing.T) {
	if _, _, err := ReadCalendarCSV(strings.NewReader("")); err == nil {
		t.Error("an empty file should be refused")
	}
	if _, _, err := ReadCalendarCSV(strings.NewReader("colour,size\nred,big\n")); err == nil {
		t.Error("a CSV without name/start/end should be refused")
	}
}

func TestWritePlanCSVCarriesCurrencyAndFlag(t *testing.T) {
	c := baseCalendar()
	c.Settings.Currency = "PHP"
	c.Settings.RoundStep = 50000
	mustPut(t, c, Event{Name: "Small day", Kind: KindFestival, Start: MustParseDate("2027-03-10"), End: MustParseDate("2027-03-10"), UpliftPct: 1})
	p, err := c.Suggest(MustParseDate("2027-03-10"), MustParseDate("2027-03-10"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WritePlanCSV(&buf, p); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "base (PHP)") || !strings.Contains(out, "suggested (PHP)") {
		t.Errorf("currency missing from headings:\n%s", out)
	}
	if !strings.Contains(out, "2000.00") {
		t.Errorf("amount not written ungrouped:\n%s", out)
	}
	if !strings.Contains(out, "yes") { // rounding_hid_uplift column
		t.Errorf("rounding flag not carried:\n%s", out)
	}
}
