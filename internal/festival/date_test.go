package festival

import (
	"testing"
	"time"
)

func TestParseDateRejectsImpossible(t *testing.T) {
	if _, err := ParseDate("2027-02-30"); err == nil {
		t.Error("2027-02-30 should be rejected, not rolled into March")
	}
	if _, err := ParseDate("2027-13-01"); err == nil {
		t.Error("month 13 should be rejected")
	}
	d, err := ParseDate("")
	if err != nil || !d.Zero() {
		t.Errorf("empty string should parse to the zero date, got %v %v", d, err)
	}
	d, err = ParseDate("2027-01-15")
	if err != nil {
		t.Fatalf("valid date errored: %v", err)
	}
	if d.Year != 2027 || d.Month != time.January || d.Day != 15 {
		t.Errorf("parsed %v, want 2027-01-15", d)
	}
}

func TestDaysBetweenAndAdd(t *testing.T) {
	a := MustParseDate("2027-01-10")
	b := MustParseDate("2027-01-17")
	if got := DaysBetween(a, b); got != 7 {
		t.Errorf("DaysBetween = %d, want 7", got)
	}
	if got := DaysBetween(b, a); got != -7 {
		t.Errorf("DaysBetween reversed = %d, want -7", got)
	}
	if got := AddDays(a, 7); !got.Equal(b) {
		t.Errorf("AddDays = %s, want %s", got, b)
	}
}

func TestWeekday(t *testing.T) {
	// 2027-01-16 is a Saturday.
	if got := MustParseDate("2027-01-16").Weekday(); got != time.Saturday {
		t.Errorf("weekday = %s, want Saturday", got)
	}
}
