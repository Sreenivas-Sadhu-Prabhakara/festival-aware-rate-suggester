package festival

import (
	"fmt"
	"strings"
)

// Money is an amount in minor units — paise for the rupee, centavos for the
// peso, a hundred to the major unit in both. It is an int64 so that a rate and
// an uplift are exact integer arithmetic: a binary float cannot represent
// ₹1,499.90 exactly, and a room rate that drifts by a centavo every time it is
// shown is a room rate nobody will trust. The unit is carried in the data model
// (this type) and shown in the interface (the currency beside every figure).
type Money int64

// MaxAmount caps a rate at a billion major units, far above any nightly room
// rate and low enough that an uplift multiply cannot overflow the int64.
const MaxAmount = Money(100_000_000_000) // 1,000,000,000.00

// ParseAmount reads a typed amount into minor units. It is deliberately strict
// about the comma, because the comma is where typed money goes wrong:
//
//   - A comma is accepted ONLY as a well-formed thousands separator, in either
//     the Indian grouping (1,00,000) or the international grouping (100,000).
//   - A decimal comma (80,50) is refused — it is not this tool's decimal mark.
//   - A misplaced group (1,5 or 1,00,00) is refused.
//   - The decimal mark is the dot, with at most two places.
//
// On any refusal the message quotes exactly what was typed, so the operator can
// see what the tool saw. An empty string is an error here; "no rate yet" is the
// caller's business, not a silent zero.
func ParseAmount(raw string) (Money, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("enter an amount")
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}

	intPart, fracPart := s, ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		if strings.IndexByte(s[dot+1:], '.') >= 0 {
			return 0, fmt.Errorf("%q has more than one decimal point", raw)
		}
		intPart, fracPart = s[:dot], s[dot+1:]
	}
	if intPart == "" {
		intPart = "0"
	}

	digits, err := ungroup(intPart)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount: %s", raw, err)
	}
	if !allDigits(fracPart) {
		return 0, fmt.Errorf("%q has something that is not a digit after the decimal point", raw)
	}
	if len(fracPart) > 2 {
		return 0, fmt.Errorf("%q has more than two places after the decimal point", raw)
	}

	// Pad the fraction to exactly two places.
	for len(fracPart) < 2 {
		fracPart += "0"
	}

	var minor int64
	for _, c := range digits + fracPart {
		minor = minor*10 + int64(c-'0')
		if Money(minor) > MaxAmount {
			return 0, fmt.Errorf("%q is larger than this tool will take", raw)
		}
	}
	if neg {
		minor = -minor
	}
	return Money(minor), nil
}

// ungroup validates comma grouping and returns the bare digits. A value with no
// comma is just checked to be digits.
func ungroup(intPart string) (string, error) {
	if !strings.Contains(intPart, ",") {
		if !allDigits(intPart) || intPart == "" {
			return "", fmt.Errorf("it has something that is not a digit")
		}
		return intPart, nil
	}
	groups := strings.Split(intPart, ",")
	for _, g := range groups {
		if !allDigits(g) || g == "" {
			return "", fmt.Errorf("the grouping is wrong")
		}
	}
	if !wellGrouped(groups) {
		return "", fmt.Errorf("the commas are not a thousands grouping (use 1,00,000 or 100,000)")
	}
	return strings.Join(groups, ""), nil
}

// wellGrouped accepts international (1 / 1,000 / 1,000,000) or Indian
// (1 / 1,000 / 1,00,000) grouping and nothing else.
func wellGrouped(groups []string) bool {
	n := len(groups)
	if n < 2 {
		return true
	}
	first, last := len(groups[0]), len(groups[n-1])
	if first < 1 || first > 3 || last != 3 {
		return false
	}
	intl, indian := true, true
	for i := 1; i < n-1; i++ { // the groups between first and last
		if len(groups[i]) != 3 {
			intl = false
		}
		if len(groups[i]) != 2 {
			indian = false
		}
	}
	if first > 2 { // a 3-digit first group cannot be Indian (1,00,000 starts with 1 or 2)
		indian = false
	}
	return intl || indian
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// RoundTo rounds an amount to the nearest step of minor units, half away from
// zero, which is the rounding a tariff rounds the way a person expects: ₹1,450
// to the nearest ₹100 is ₹1,500, and ₹1,449 is ₹1,400. A step of 0 or 1 leaves
// the amount at the exact minor unit. The step and this rule are shown in the
// interface and tested.
func RoundTo(amount, step Money) Money {
	if step <= 1 {
		return amount
	}
	neg := amount < 0
	if neg {
		amount = -amount
	}
	rem := amount % step
	amount -= rem
	if rem*2 >= step {
		amount += step
	}
	if neg {
		return -amount
	}
	return amount
}

// Uplift applies a whole-percent uplift to a base amount and rounds the result
// to step. The uplift is an integer percent ADDED to the base (50 = +50%, the
// rate becomes 1.5× base), so the arithmetic is base*(100+pct)/100 done in
// integers, then rounded. Returned alongside is the plain, unrounded figure so
// a caller can show both.
func Uplift(base Money, pct int, step Money) (suggested, exact Money) {
	// base*(100+pct) cannot overflow: base <= MaxAmount (1e11) and pct <= 500,
	// so the product is at most 6e13, far inside int64.
	scaled := int64(base) * int64(100+pct)
	exact = Money(divRoundHalfUp(scaled, 100))
	return RoundTo(exact, step), exact
}

// divRoundHalfUp divides a by b (b > 0) rounding a half away from zero.
func divRoundHalfUp(a, b int64) int64 {
	if a < 0 {
		return -divRoundHalfUp(-a, b)
	}
	return (a + b/2) / b
}

// Major returns the whole-and-fraction string with two places and no grouping,
// e.g. 149990 -> "1499.90". This is the form the tool writes back into an input
// so it reads clean back through ParseAmount — a grouped pre-fill is exactly the
// round-trip trap, so pre-fills carry no commas.
func (m Money) Major() string {
	neg := m < 0
	v := int64(m)
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%d.%02d", v/100, v%100)
	if neg {
		s = "-" + s
	}
	return s
}
