package festival

import "testing"

func TestParseAmountGroupings(t *testing.T) {
	ok := []struct {
		in   string
		want Money
	}{
		{"1500", 150000},
		{"1500.50", 150050},
		{"1,500", 150000},        // international grouping
		{"100,000", 10000000},    // international grouping
		{"1,00,000", 10000000},   // Indian grouping, same value
		{"1,000,000", 100000000}, // international
		{"12,34,567", 123456700}, // Indian
		{"0.5", 50},              // half a unit
		{"1500.5", 150050},       // one decimal place padded
		{" 2499.90 ", 249990},    // trimmed
	}
	for _, c := range ok {
		got, err := ParseAmount(c.in)
		if err != nil {
			t.Errorf("ParseAmount(%q) errored: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseAmount(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseAmountRejectsBadCommas(t *testing.T) {
	// The comma traps from the brief: a decimal comma and a misplaced group
	// must be refused, never silently reinterpreted.
	bad := []string{"80,50", "1,5", "1,00,00", "1,,000", "1500,", ",500", "12.3.4", "abc", ""}
	for _, in := range bad {
		if got, err := ParseAmount(in); err == nil {
			t.Errorf("ParseAmount(%q) should have failed, got %d", in, got)
		}
	}
}

func TestMajorRoundTrips(t *testing.T) {
	// Every value the tool writes into a form must read back through the same
	// parser; Major() writes ungrouped so it always does.
	for _, m := range []Money{0, 5, 99, 150000, 249990, 10000000, MaxAmount} {
		back, err := ParseAmount(m.Major())
		if err != nil {
			t.Errorf("Major()=%q of %d did not re-parse: %v", m.Major(), m, err)
			continue
		}
		if back != m {
			t.Errorf("round trip of %d via %q gave %d", m, m.Major(), back)
		}
	}
}

func TestRoundTo(t *testing.T) {
	cases := []struct {
		amount, step, want Money
	}{
		{145000, 10000, 150000}, // 1450 -> nearest 100 -> 1500 (half away from zero)
		{144999, 10000, 140000}, // 1449.99 -> 1400
		{145000, 0, 145000},     // no step
		{145000, 1, 145000},     // step of 1 is exact
		{125000, 50000, 150000}, // 1250 -> nearest 500 -> 1500 (exactly half rounds up)
		{124999, 50000, 100000}, // 1249.99 -> 1000
	}
	for _, c := range cases {
		if got := RoundTo(c.amount, c.step); got != c.want {
			t.Errorf("RoundTo(%d, %d) = %d, want %d", c.amount, c.step, got, c.want)
		}
	}
}

func TestUplift(t *testing.T) {
	// 2000.00 base, +50%, rounded to nearest 100 -> 3000.00.
	sug, exact := Uplift(200000, 50, 10000)
	if exact != 300000 {
		t.Errorf("exact = %d, want 300000", exact)
	}
	if sug != 300000 {
		t.Errorf("suggested = %d, want 300000", sug)
	}

	// 0% leaves base untouched.
	sug, exact = Uplift(199990, 0, 0)
	if sug != 199990 || exact != 199990 {
		t.Errorf("0%% uplift changed the rate: %d / %d", sug, exact)
	}

	// An uplift smaller than the rounding step is eaten by the rounding: the
	// exact figure moves but the rounded one lands back on the base.
	sug, exact = Uplift(200000, 1, 50000) // 2000 +1% = 2020, nearest 500 -> 2000
	if exact != 202000 {
		t.Errorf("exact = %d, want 202000", exact)
	}
	if sug != 200000 {
		t.Errorf("suggested = %d, want 200000 (rounding ate the uplift)", sug)
	}
}
