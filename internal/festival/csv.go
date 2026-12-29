package festival

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Two CSV jobs. The calendar round-trips: the owner can download their events,
// edit them in a spreadsheet and load them back, and what is read back parses
// through exactly the same validation as a typed event. The plan is a one-way
// export of the suggestion for a range — a worksheet to read, not to re-import,
// so its money is written plain (no thousands grouping) and never read back.

var calendarHeader = []string{"name", "region", "kind", "start", "end", "uplift_pct", "min_stay", "note"}

// WriteCalendarCSV writes every event as a row under calendarHeader. The id is
// deliberately left out: a row brought back in is a fresh event, never a silent
// update of one by a number the owner never sees.
func WriteCalendarCSV(w io.Writer, c *Calendar) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(calendarHeader); err != nil {
		return err
	}
	for _, e := range c.Events {
		row := []string{
			e.Name,
			e.Region,
			string(e.Kind),
			e.Start.String(),
			e.End.String(),
			strconv.Itoa(e.UpliftPct),
			strconv.Itoa(e.MinStay),
			e.Note,
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ReadCalendarCSV parses events from a CSV with the header's named columns in
// any order. A row that will not validate is skipped with a warning rather than
// failing the whole import, but a file that is not CSV at all, or has no usable
// header, is refused outright — an unreadable file must not open as an empty
// calendar.
func ReadCalendarCSV(r io.Reader) ([]Event, []string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	rows, err := cr.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("this does not read as a CSV file: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("the file is empty")
	}

	index, err := headerIndex(rows[0])
	if err != nil {
		return nil, nil, err
	}

	events := []Event{}
	warnings := []string{}
	get := func(row []string, name string) string {
		i, ok := index[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	for n, row := range rows[1:] {
		line := n + 2 // 1-based, past the header
		if isBlankRow(row) {
			continue
		}
		e, err := rowToEvent(row, get)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("row %d skipped: %s", line, err))
			continue
		}
		events = append(events, e)
	}
	if len(events) == 0 && len(warnings) == 0 {
		return nil, nil, fmt.Errorf("the file has a header but no event rows")
	}
	return events, warnings, nil
}

func rowToEvent(row []string, get func([]string, string) string) (Event, error) {
	start, err := ParseDate(get(row, "start"))
	if err != nil {
		return Event{}, fmt.Errorf("start date: %s", err)
	}
	end, err := ParseDate(get(row, "end"))
	if err != nil {
		return Event{}, fmt.Errorf("end date: %s", err)
	}
	uplift, err := parseIntField(get(row, "uplift_pct"), 0)
	if err != nil {
		return Event{}, fmt.Errorf("uplift: %s", err)
	}
	minStay, err := parseIntField(get(row, "min_stay"), 0)
	if err != nil {
		return Event{}, fmt.Errorf("minimum stay: %s", err)
	}
	e := Event{
		Name:      get(row, "name"),
		Region:    get(row, "region"),
		Kind:      parseKind(get(row, "kind")),
		Start:     start,
		End:       end,
		UpliftPct: uplift,
		MinStay:   minStay,
		Note:      get(row, "note"),
	}
	e.trim()
	if err := e.validate(); err != nil {
		return Event{}, err
	}
	return e, nil
}

// parseKind maps the kind column, defaulting a blank to a festival. An unknown
// word is left as-is so validate rejects it loudly rather than guessing.
func parseKind(raw string) EventKind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "festival":
		return KindFestival
	case "holiday":
		return KindHoliday
	default:
		return EventKind(raw)
	}
}

func parseIntField(raw string, zero int) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return zero, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%q is not a whole number", raw)
	}
	return n, nil
}

func headerIndex(header []string) (map[string]int, error) {
	index := map[string]int{}
	for i, h := range header {
		index[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"name", "start", "end"} {
		if _, ok := index[need]; !ok {
			return nil, fmt.Errorf("the CSV needs a header row with at least name, start and end columns")
		}
	}
	return index, nil
}

func isBlankRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// WritePlanCSV writes the suggestion for each night. The currency is in the
// column heading so a bare number is never mistaken for a different unit.
func WritePlanCSV(w io.Writer, p Plan) error {
	cw := csv.NewWriter(w)
	unit := p.Currency
	if unit == "" {
		unit = "amount"
	}
	header := []string{
		"night", "weekday", "weekend",
		"base (" + unit + ")", "uplift_pct", "suggested (" + unit + ")",
		"rounding_hid_uplift", "min_stay_nights", "reasons",
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, d := range p.Days {
		var reasons []string
		for _, r := range d.Reasons {
			reasons = append(reasons, fmt.Sprintf("%s (+%d%%)", r.Label, r.UpliftPct))
		}
		row := []string{
			d.Date.String(),
			d.Weekday,
			yesNo(d.Weekend),
			d.BaseRate.Major(),
			strconv.Itoa(d.ChosenPct),
			d.Suggested.Major(),
			yesNo(d.RoundingAtePct),
			strconv.Itoa(d.MinStay),
			strings.Join(reasons, "; "),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
