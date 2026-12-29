package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/festival-aware-rate-suggester/internal/festival"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large, and a calendar of a few hundred events is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// defaultPlanDays is how far ahead the plan looks when only a start is given.
const defaultPlanDays = 30

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no outbound request of any
// kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/plan", s.handlePlan)
	s.mux.HandleFunc("GET /api/plan.csv", s.handleExportPlan)
	s.mux.HandleFunc("GET /api/calendar.csv", s.handleExportCalendar)

	s.mux.HandleFunc("PUT /api/event", s.handlePutEvent)
	s.mux.HandleFunc("DELETE /api/event", s.handleDeleteEvent)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/calendar.csv", s.handleImportCalendar)
}

// ---------- reads ----------

type stateResponse struct {
	Today      festival.Date        `json:"today"`
	DataFile   string               `json:"dataFile"`
	Settings   festival.Settings    `json:"settings"`
	Events     []festival.Event     `json:"events"`
	LookAlikes []festival.LookAlike `json:"lookAlikes"`
	Kinds      []string             `json:"kinds"`
	Defaults   festival.Settings    `json:"defaults"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:    festival.Today(),
		DataFile: s.store.Path(),
		Events:   []festival.Event{},
		Kinds:    []string{string(festival.KindFestival), string(festival.KindHoliday)},
		Defaults: festival.DefaultSettings(),
	}
	s.store.Read(func(c *festival.Calendar) {
		out.Settings = c.Settings
		out.Events = append(out.Events, c.Events...)
		out.LookAlikes = c.LookAlikes()
	})
	if out.LookAlikes == nil {
		out.LookAlikes = []festival.LookAlike{}
	}
	writeJSON(w, http.StatusOK, out)
}

// planRange reads from/to from the query. from defaults to today; if to is
// absent it is `days` nights from from (default 30). Today is read now, so a
// page left open overnight asks about the new day, not yesterday.
func (s *Server) planRange(r *http.Request) (from, to festival.Date, err error) {
	query := r.URL.Query()
	from, err = festival.ParseDate(query.Get("from"))
	if err != nil {
		return
	}
	if from.Zero() {
		from = festival.Today()
	}
	to, err = festival.ParseDate(query.Get("to"))
	if err != nil {
		return
	}
	if to.Zero() {
		days := defaultPlanDays
		if raw := strings.TrimSpace(query.Get("days")); raw != "" {
			n, convErr := strconv.Atoi(raw)
			if convErr != nil || n < 1 || n > festival.MaxPlanDays {
				err = fmt.Errorf("%q is not a number of nights between 1 and %d", raw, festival.MaxPlanDays)
				return
			}
			days = n
		}
		to = festival.AddDays(from, days-1)
	}
	return
}

func (s *Server) plan(r *http.Request) (festival.Plan, error) {
	from, to, err := s.planRange(r)
	if err != nil {
		return festival.Plan{}, err
	}
	var plan festival.Plan
	var planErr error
	s.store.Read(func(c *festival.Calendar) {
		plan, planErr = c.Suggest(from, to)
	})
	return plan, planErr
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	plan, err := s.plan(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleExportPlan(w http.ResponseWriter, r *http.Request) {
	plan, err := s.plan(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rate-suggestions.csv"`)
	_ = festival.WritePlanCSV(w, plan)
}

func (s *Server) handleExportCalendar(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="festival-calendar.csv"`)
	s.store.Read(func(c *festival.Calendar) {
		_ = festival.WriteCalendarCSV(w, c)
	})
}

// ---------- writes ----------

func (s *Server) handlePutEvent(w http.ResponseWriter, r *http.Request) {
	var in festival.Event
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved festival.Event
	if err := s.store.Write(func(c *festival.Calendar) error {
		var err error
		saved, err = c.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteEvent(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which event? no id given"))
		return
	}
	if err := s.store.Write(func(c *festival.Calendar) error {
		if !c.Remove(id) {
			return fmt.Errorf("no event has id %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

// settingsRequest carries money as the text the owner typed, so the one strict
// parser in money.go handles the comma — the form never sends a pre-rounded
// float. Numeric rules are plain integers.
type settingsRequest struct {
	Property             string `json:"property"`
	Currency             string `json:"currency"`
	BaseRate             string `json:"baseRate"`
	RoundStep            string `json:"roundStep"`
	WeekendDays          []int  `json:"weekendDays"`
	WeekendUpliftPct     int    `json:"weekendUpliftPct"`
	LongWeekendUpliftPct int    `json:"longWeekendUpliftPct"`
	LongWeekendMinDays   int    `json:"longWeekendMinDays"`
	DefaultMinStay       int    `json:"defaultMinStay"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	base, err := parseMoneyField(in.BaseRate, "base rate")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	step, err := parseMoneyField(in.RoundStep, "rounding step")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	next := festival.Settings{
		Property:             in.Property,
		Currency:             in.Currency,
		BaseRate:             base,
		RoundStep:            step,
		WeekendDays:          in.WeekendDays,
		WeekendUpliftPct:     in.WeekendUpliftPct,
		LongWeekendUpliftPct: in.LongWeekendUpliftPct,
		LongWeekendMinDays:   in.LongWeekendMinDays,
		DefaultMinStay:       in.DefaultMinStay,
	}
	if err := s.store.Write(func(c *festival.Calendar) error {
		return c.SetSettings(next)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type importResponse struct {
	Mode     string   `json:"mode"`
	Events   int      `json:"events"`
	Imported int      `json:"imported"`
	Warnings []string `json:"warnings"`
}

func (s *Server) handleImportCalendar(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	imported, warnings, err := festival.ReadCalendarCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	out := importResponse{Mode: mode, Imported: len(imported), Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}

	switch mode {
	case "replace":
		if err := s.store.Replace(imported); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	case "merge":
		if err := s.store.Write(func(c *festival.Calendar) error {
			for _, e := range imported {
				e.ID = "" // a merged row is always a new event
				if _, err := c.Put(e); err != nil {
					out.Warnings = append(out.Warnings, err.Error())
				}
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}

	s.store.Read(func(c *festival.Calendar) { out.Events = len(c.Events) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// parseMoneyField reads a typed amount, treating an empty string as zero
// (no rate / exact rounding), and routing everything else through the one
// strict parser.
func parseMoneyField(raw, what string) (festival.Money, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	m, err := festival.ParseAmount(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %s", what, err)
	}
	if m < 0 {
		return 0, fmt.Errorf("the %s cannot be negative", what)
	}
	return m, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
