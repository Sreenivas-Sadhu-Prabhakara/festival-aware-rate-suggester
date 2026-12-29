package festival

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// This file holds the owner's own calendar and pricing settings. Nothing in it
// is seeded with real festival dates: a fiesta, a mela and most national
// holidays move from year to year — many follow a lunar calendar, and the
// Philippines and India both declare their holiday lists afresh each year — so
// a date shipped in the tool would be wrong for some year and price a property
// for the wrong day. The calendar is the owner's to fill from their own region.

// EventKind separates the two things a date can be. A festival drives demand and
// carries a suggested uplift. A holiday is a non-working day: it drives the
// long-weekend detection as well as, optionally, its own uplift. Only holidays
// count towards a long weekend — a festival is not a day off work.
type EventKind string

const (
	KindFestival EventKind = "festival"
	KindHoliday  EventKind = "holiday"
)

// MaxUpliftPct caps a suggested uplift. 500% (the rate becomes six times base)
// is far above any real festival pricing and keeps the money multiply inside
// int64, which money.go relies on.
const MaxUpliftPct = 500

// MaxMinStay caps a minimum-stay suggestion at a year of nights.
const MaxMinStay = 365

// Event is one dated demand window the owner wants to price around.
type Event struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Region    string    `json:"region"`
	Kind      EventKind `json:"kind"`
	Start     Date      `json:"start"`
	End       Date      `json:"end"`
	UpliftPct int       `json:"upliftPct"`
	MinStay   int       `json:"minStay"`
	Note      string    `json:"note"`
}

// covers reports whether a night falls inside the window, which is inclusive of
// both the first and the last day: a fiesta recorded 15–17 January is busy on
// the 17th too, and a one-day window (start == end) covers that single day.
func (e Event) covers(d Date) bool {
	if e.Start.Zero() || e.End.Zero() {
		return false
	}
	return !d.Before(e.Start) && !d.After(e.End)
}

func (e Event) validate() error {
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("an event needs a name")
	}
	if e.Kind != KindFestival && e.Kind != KindHoliday {
		return fmt.Errorf("%q is not an event kind: use %q or %q", e.Kind, KindFestival, KindHoliday)
	}
	if e.Start.Zero() || e.End.Zero() {
		return fmt.Errorf("event %q needs a start date and an end date", e.Name)
	}
	if e.End.Before(e.Start) {
		return fmt.Errorf("event %q ends on %s, before it starts on %s", e.Name, e.End, e.Start)
	}
	if e.UpliftPct < 0 || e.UpliftPct > MaxUpliftPct {
		return fmt.Errorf("the uplift for %q must be between 0 and %d per cent", e.Name, MaxUpliftPct)
	}
	if e.MinStay < 0 || e.MinStay > MaxMinStay {
		return fmt.Errorf("the minimum stay for %q must be between 0 and %d nights", e.Name, MaxMinStay)
	}
	return nil
}

func (e *Event) trim() {
	e.ID = strings.TrimSpace(e.ID)
	e.Name = strings.TrimSpace(e.Name)
	e.Region = strings.TrimSpace(e.Region)
	e.Note = strings.TrimSpace(e.Note)
	if e.Kind == "" {
		e.Kind = KindFestival
	}
}

// nameKey folds an event name so that "Sinulog", "sinulog" and "  Sinulog "
// are one key, which is how near-duplicates are found. Only letters and digits
// survive, lower-cased; spaces and punctuation are dropped.
func nameKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Settings are the owner's pricing rules, all of them their own numbers. None
// of them is a statutory figure.
type Settings struct {
	Property             string `json:"property"`
	Currency             string `json:"currency"`
	BaseRate             Money  `json:"baseRate"`
	RoundStep            Money  `json:"roundStep"`
	WeekendDays          []int  `json:"weekendDays"` // 0 = Sunday ... 6 = Saturday
	WeekendUpliftPct     int    `json:"weekendUpliftPct"`
	LongWeekendUpliftPct int    `json:"longWeekendUpliftPct"`
	LongWeekendMinDays   int    `json:"longWeekendMinDays"` // a run this long or longer is a long weekend
	DefaultMinStay       int    `json:"defaultMinStay"`     // nights
}

// DefaultSettings is where a new calendar starts: Saturday and Sunday as the
// weekend, three-day runs as a long weekend, no base rate and no uplift yet.
// The owner types their own base rate and decides their own uplifts.
func DefaultSettings() Settings {
	return Settings{
		Currency:           "",
		BaseRate:           0,
		RoundStep:          0,
		WeekendDays:        []int{int(time.Saturday), int(time.Sunday)},
		LongWeekendMinDays: 3,
		DefaultMinStay:     1,
	}
}

func (s *Settings) normalise() {
	s.Property = strings.TrimSpace(s.Property)
	s.Currency = strings.TrimSpace(s.Currency)
	if s.BaseRate < 0 {
		s.BaseRate = 0
	}
	if s.RoundStep < 0 {
		s.RoundStep = 0
	}
	if s.LongWeekendMinDays < 2 {
		s.LongWeekendMinDays = 2
	}
	if s.DefaultMinStay < 1 {
		s.DefaultMinStay = 1
	}
	s.WeekendDays = normaliseWeekdays(s.WeekendDays)
}

func (s *Settings) validate() error {
	if s.BaseRate < 0 || s.BaseRate > MaxAmount {
		return fmt.Errorf("the base rate is out of range")
	}
	if s.RoundStep < 0 || s.RoundStep > MaxAmount {
		return fmt.Errorf("the rounding step is out of range")
	}
	if s.WeekendUpliftPct < 0 || s.WeekendUpliftPct > MaxUpliftPct {
		return fmt.Errorf("the weekend uplift must be between 0 and %d per cent", MaxUpliftPct)
	}
	if s.LongWeekendUpliftPct < 0 || s.LongWeekendUpliftPct > MaxUpliftPct {
		return fmt.Errorf("the long-weekend uplift must be between 0 and %d per cent", MaxUpliftPct)
	}
	if s.LongWeekendMinDays < 2 || s.LongWeekendMinDays > 14 {
		return fmt.Errorf("a long weekend must be between 2 and 14 days")
	}
	if s.DefaultMinStay < 1 || s.DefaultMinStay > MaxMinStay {
		return fmt.Errorf("the default minimum stay must be between 1 and %d nights", MaxMinStay)
	}
	for _, d := range s.WeekendDays {
		if d < 0 || d > 6 {
			return fmt.Errorf("%d is not a day of the week (0 is Sunday, 6 is Saturday)", d)
		}
	}
	return nil
}

// isWeekend reports whether a weekday is in the owner's weekend set.
func (s Settings) isWeekend(wd time.Weekday) bool {
	for _, d := range s.WeekendDays {
		if time.Weekday(d) == wd {
			return true
		}
	}
	return false
}

// normaliseWeekdays sorts, de-duplicates and drops out-of-range weekday numbers.
func normaliseWeekdays(in []int) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, d := range in {
		if d < 0 || d > 6 || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	sort.Ints(out)
	return out
}

// Calendar is the whole owner-held file: their pricing settings and their list
// of events. It is planning data the owner edits freely — not a statutory
// register — so events can be changed and removed, and totals are worked out
// fresh each time rather than stored.
type Calendar struct {
	Settings Settings `json:"settings"`
	Events   []Event  `json:"events"`
}

// New starts an empty calendar with the default settings and no events.
func New() *Calendar {
	return &Calendar{Settings: DefaultSettings(), Events: []Event{}}
}

// Normalise tidies a calendar loaded from disk: trims text, fills defaults,
// gives every event a unique id, and sorts events by date then name.
func (c *Calendar) Normalise() {
	c.Settings.normalise()
	if c.Events == nil {
		c.Events = []Event{}
	}
	used := map[string]bool{}
	for i := range c.Events {
		c.Events[i].trim()
	}
	// Assign ids after trimming; reassign any that are empty or clash so a
	// hand-edited or older file cannot leave two events sharing one id.
	for i := range c.Events {
		id := c.Events[i].ID
		if id == "" || used[id] {
			id = c.nextID(used)
			c.Events[i].ID = id
		}
		used[id] = true
	}
	sort.SliceStable(c.Events, func(i, j int) bool {
		a, b := c.Events[i], c.Events[j]
		if !a.Start.Equal(b.Start) {
			return a.Start.Before(b.Start)
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
}

// nextID returns the lowest positive integer id not already in use.
func (c *Calendar) nextID(used map[string]bool) string {
	for n := 1; ; n++ {
		id := strconv.Itoa(n)
		if !used[id] {
			return id
		}
	}
}

// SetSettings validates and stores the owner's pricing settings. A bad figure
// is refused so a rate typed wrong cannot be saved and then quietly drive every
// later suggestion.
func (c *Calendar) SetSettings(next Settings) error {
	next.normalise()
	if err := next.validate(); err != nil {
		return err
	}
	c.Settings = next
	return nil
}

// Find returns the event with an id, and whether it was there.
func (c *Calendar) Find(id string) (Event, bool) {
	for _, e := range c.Events {
		if e.ID == id {
			return e, true
		}
	}
	return Event{}, false
}

// Put validates and stores an event, updating the one with the same id or, when
// the id is empty, adding a new one. The stored event is returned with its id.
func (c *Calendar) Put(e Event) (Event, error) {
	e.trim()
	if err := e.validate(); err != nil {
		return Event{}, err
	}
	if e.ID != "" {
		for i := range c.Events {
			if c.Events[i].ID == e.ID {
				c.Events[i] = e
				c.Normalise()
				return e, nil
			}
		}
		return Event{}, fmt.Errorf("no event has id %q to update", e.ID)
	}
	used := map[string]bool{}
	for _, ex := range c.Events {
		used[ex.ID] = true
	}
	e.ID = c.nextID(used)
	c.Events = append(c.Events, e)
	c.Normalise()
	return e, nil
}

// Remove deletes the event with an id and reports whether one was there.
func (c *Calendar) Remove(id string) bool {
	for i := range c.Events {
		if c.Events[i].ID == id {
			c.Events = append(c.Events[:i], c.Events[i+1:]...)
			return true
		}
	}
	return false
}

// LookAlike is a pair of events whose names fold to the same key but are typed
// differently — "Diwali" and "diwali ", "Sinulog" and "Sinulog Festival" do
// not, but "Sinulog" and "sinulog" do. Shown beside the plan so a calendar
// split in two by a typo is caught before it quietly halves the demand picture.
type LookAlike struct {
	Key   string   `json:"key"`
	Names []string `json:"names"`
}

// LookAlikes finds names that fold to one key but were typed more than one way.
func (c *Calendar) LookAlikes() []LookAlike {
	byKey := map[string]map[string]bool{}
	order := []string{}
	for _, e := range c.Events {
		k := nameKey(e.Name)
		if k == "" {
			continue
		}
		if byKey[k] == nil {
			byKey[k] = map[string]bool{}
			order = append(order, k)
		}
		byKey[k][e.Name] = true
	}
	out := []LookAlike{}
	for _, k := range order {
		if len(byKey[k]) < 2 {
			continue
		}
		names := make([]string, 0, len(byKey[k]))
		for n := range byKey[k] {
			names = append(names, n)
		}
		sort.Strings(names)
		out = append(out, LookAlike{Key: k, Names: names})
	}
	return out
}
