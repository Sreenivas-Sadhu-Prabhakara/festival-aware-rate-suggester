package festival

import (
	"fmt"
	"sort"
)

// The engine. Given the owner's calendar and a range of nights, it suggests a
// rate and a minimum stay for each night. Three rules it holds to:
//
//   - It never sums uplifts. When a fiesta falls on a long weekend, two reasons
//     apply; the suggestion takes the single strongest, and lists both so the
//     owner sees why. Summing them would invent a rate nobody chose.
//   - A night with no applicable event is the base rate, plainly so. But "no
//     event covers these nights" and "there are no events in your calendar at
//     all" are different answers, and the plan reports which it is — an empty
//     calendar must never read as a quiet all-clear.
//   - Every figure is derived here, now, from the current settings. Nothing is
//     stored, so a base rate changed a minute ago cannot leave a stale price on
//     screen.

// MaxPlanDays caps the span so one request cannot ask for a decade of nights.
const MaxPlanDays = 400

// Basis names where a reason for an uplift came from.
type Basis string

const (
	BasisEvent       Basis = "event"
	BasisWeekend     Basis = "weekend"
	BasisLongWeekend Basis = "long-weekend"
)

// Reason is one thing pushing a night's rate or minimum stay. Several can apply
// to one night; the suggestion takes the strongest uplift and the longest stay
// among them.
type Reason struct {
	Basis     Basis  `json:"basis"`
	Label     string `json:"label"`
	Region    string `json:"region,omitempty"`
	UpliftPct int    `json:"upliftPct"`
	MinStay   int    `json:"minStay"`
}

// DaySuggestion is the advice for one night.
type DaySuggestion struct {
	Date           Date     `json:"date"`
	Weekday        string   `json:"weekday"`
	Weekend        bool     `json:"weekend"`
	Reasons        []Reason `json:"reasons"`
	ChosenPct      int      `json:"chosenPct"`
	BaseRate       Money    `json:"baseRate"`
	SuggestedExact Money    `json:"suggestedExact"`
	Suggested      Money    `json:"suggested"`
	MinStay        int      `json:"minStay"`
	// RoundingAtePct is true when an uplift was chosen but rounding pulled the
	// suggested rate all the way back to the base, so the advice reads "no
	// change" for a reason that is the rounding step, not the demand.
	RoundingAtePct bool `json:"roundingAtePct"`
}

// Plan is the whole suggestion over a range.
type Plan struct {
	From           Date            `json:"from"`
	To             Date            `json:"to"`
	Currency       string          `json:"currency"`
	BaseRate       Money           `json:"baseRate"`
	RoundStep      Money           `json:"roundStep"`
	Days           []DaySuggestion `json:"days"`
	EventsLoaded   int             `json:"eventsLoaded"`
	DaysWithUplift int             `json:"daysWithUplift"`
	LookAlikes     []LookAlike     `json:"lookAlikes"`
}

// run is a stretch of consecutive non-working days, used for the long weekend.
type run struct {
	length int
	start  Date
	end    Date
}

// Suggest builds the plan for the nights from `from` to `to`, inclusive.
func (c *Calendar) Suggest(from, to Date) (Plan, error) {
	if from.Zero() || to.Zero() {
		return Plan{}, fmt.Errorf("choose a first night and a last night")
	}
	if to.Before(from) {
		return Plan{}, fmt.Errorf("the range ends on %s, before it starts on %s", to, from)
	}
	span := DaysBetween(from, to) + 1
	if span > MaxPlanDays {
		return Plan{}, fmt.Errorf("that range is %d nights; this tool plans at most %d at a time", span, MaxPlanDays)
	}
	if c.Settings.BaseRate <= 0 {
		return Plan{}, fmt.Errorf("set your base nightly rate first, so a suggestion has something to work from")
	}

	s := c.Settings
	runs := c.longWeekendRuns(from, to)

	plan := Plan{
		From:         from,
		To:           to,
		Currency:     s.Currency,
		BaseRate:     s.BaseRate,
		RoundStep:    s.RoundStep,
		Days:         make([]DaySuggestion, 0, span),
		EventsLoaded: len(c.Events),
		LookAlikes:   c.LookAlikes(),
	}

	for d := from; !d.After(to); d = AddDays(d, 1) {
		day := c.suggestDay(d, runs)
		if day.ChosenPct > 0 {
			plan.DaysWithUplift++
		}
		plan.Days = append(plan.Days, day)
	}
	return plan, nil
}

// suggestDay works out one night from the events and the long-weekend map.
func (c *Calendar) suggestDay(d Date, runs map[string]run) DaySuggestion {
	s := c.Settings
	wd := d.Weekday()
	day := DaySuggestion{
		Date:     d,
		Weekday:  wd.String(),
		Weekend:  s.isWeekend(wd),
		Reasons:  []Reason{},
		BaseRate: s.BaseRate,
		MinStay:  s.DefaultMinStay,
	}

	for _, e := range c.Events {
		if !e.covers(d) {
			continue
		}
		day.Reasons = append(day.Reasons, Reason{
			Basis:     BasisEvent,
			Label:     e.Name,
			Region:    e.Region,
			UpliftPct: e.UpliftPct,
			MinStay:   e.MinStay,
		})
	}

	if day.Weekend && s.WeekendUpliftPct > 0 {
		day.Reasons = append(day.Reasons, Reason{
			Basis:     BasisWeekend,
			Label:     "Weekend",
			UpliftPct: s.WeekendUpliftPct,
		})
	}

	if r, ok := runs[d.String()]; ok {
		// The whole run is the suggested minimum stay: a four-day long weekend
		// is worth asking a guest to book all four nights.
		day.Reasons = append(day.Reasons, Reason{
			Basis:     BasisLongWeekend,
			Label:     fmt.Sprintf("Long weekend, %d days (%s to %s)", r.length, r.start, r.end),
			UpliftPct: s.LongWeekendUpliftPct,
			MinStay:   r.length,
		})
	}

	for _, reason := range day.Reasons {
		if reason.UpliftPct > day.ChosenPct {
			day.ChosenPct = reason.UpliftPct
		}
		if reason.MinStay > day.MinStay {
			day.MinStay = reason.MinStay
		}
	}

	day.Suggested, day.SuggestedExact = Uplift(s.BaseRate, day.ChosenPct, s.RoundStep)
	day.RoundingAtePct = day.ChosenPct > 0 && day.Suggested == s.BaseRate
	return day
}

// longWeekendRuns maps every night in [from, to] that belongs to a run of
// consecutive non-working days at least Settings.LongWeekendMinDays long, to
// the run it belongs to. Only holidays and the owner's weekend days count as
// non-working; a festival is a busy day, not a day off. The scan reaches a few
// days either side of the range so a run that starts before `from` or ends
// after `to` is still found whole.
func (c *Calendar) longWeekendRuns(from, to Date) map[string]run {
	threshold := c.Settings.LongWeekendMinDays
	if threshold < 2 {
		threshold = 2
	}
	// A run can be at most as long as it is; padding by the threshold on each
	// side is enough to see any run touching the range in full.
	pad := threshold + 1
	scanFrom := AddDays(from, -pad)
	scanTo := AddDays(to, pad)

	out := map[string]run{}
	var cur []Date
	flush := func() {
		if len(cur) >= threshold {
			r := run{length: len(cur), start: cur[0], end: cur[len(cur)-1]}
			for _, d := range r.start.daysTo(r.end) {
				if !d.Before(from) && !d.After(to) {
					out[d.String()] = r
				}
			}
		}
		cur = nil
	}
	for d := scanFrom; !d.After(scanTo); d = AddDays(d, 1) {
		if c.nonWorking(d) {
			cur = append(cur, d)
		} else {
			flush()
		}
	}
	flush()
	return out
}

// nonWorking reports whether a day is a weekend day or carries a holiday event.
func (c *Calendar) nonWorking(d Date) bool {
	if c.Settings.isWeekend(d.Weekday()) {
		return true
	}
	for _, e := range c.Events {
		if e.Kind == KindHoliday && e.covers(d) {
			return true
		}
	}
	return false
}

// daysTo returns every date from d to end inclusive.
func (d Date) daysTo(end Date) []Date {
	var out []Date
	for x := d; !x.After(end); x = AddDays(x, 1) {
		out = append(out, x)
	}
	return out
}

// PeakNights returns the nights of the plan that carry an uplift, worst first,
// for a short "these are the dates to raise" summary.
func (p Plan) PeakNights() []DaySuggestion {
	peak := make([]DaySuggestion, 0)
	for _, d := range p.Days {
		if d.ChosenPct > 0 {
			peak = append(peak, d)
		}
	}
	sort.SliceStable(peak, func(i, j int) bool {
		if peak[i].ChosenPct != peak[j].ChosenPct {
			return peak[i].ChosenPct > peak[j].ChosenPct
		}
		return peak[i].Date.Before(peak[j].Date)
	})
	return peak
}
