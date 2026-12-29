package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/festival-aware-rate-suggester/internal/festival"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, fs.FS(emptyFS{}))
}

type emptyFS struct{}

func (emptyFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }

func do(t *testing.T, s *Server, method, target string, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// Saving the base rate as typed text with a thousands comma must go through the
// one strict parser and land as exact minor units.
func TestSettingsAcceptsGroupedBaseRate(t *testing.T) {
	s := newTestServer(t)
	rec := do(t, s, "PUT", "/api/settings", `{"baseRate":"1,00,000","roundStep":"100","currency":"INR","weekendDays":[0,6],"longWeekendMinDays":3,"defaultMinStay":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var state stateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Settings.BaseRate != 10000000 { // 100000.00
		t.Errorf("base rate = %d, want 10000000", state.Settings.BaseRate)
	}
	if state.Settings.RoundStep != 10000 { // 100.00
		t.Errorf("round step = %d, want 10000", state.Settings.RoundStep)
	}
}

func TestSettingsRejectsDecimalComma(t *testing.T) {
	s := newTestServer(t)
	rec := do(t, s, "PUT", "/api/settings", `{"baseRate":"1500,50","weekendDays":[0,6]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

func TestEventLifecycleAndPlan(t *testing.T) {
	s := newTestServer(t)

	// Need a base rate before a plan will compute.
	if rec := do(t, s, "PUT", "/api/settings", `{"baseRate":"2000","roundStep":"100","weekendDays":[0,6],"longWeekendMinDays":3,"defaultMinStay":1}`); rec.Code != http.StatusOK {
		t.Fatalf("settings: %s", rec.Body.String())
	}

	// Add an event.
	rec := do(t, s, "PUT", "/api/event", `{"name":"Fiesta","kind":"festival","start":"2027-01-15","end":"2027-01-17","upliftPct":50,"minStay":2}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("put event: %s", rec.Body.String())
	}
	var saved festival.Event
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" {
		t.Fatal("saved event got no id")
	}

	// Plan across the window and check the 16th carries the uplift.
	rec = do(t, s, "GET", "/api/plan?from=2027-01-14&to=2027-01-18", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("plan: %s", rec.Body.String())
	}
	var plan festival.Plan
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, d := range plan.Days {
		if d.Date.String() == "2027-01-16" {
			found = true
			if d.ChosenPct != 50 || d.Suggested != 300000 {
				t.Errorf("Jan 16: pct %d suggested %d, want 50 / 300000", d.ChosenPct, d.Suggested)
			}
		}
	}
	if !found {
		t.Error("plan missing Jan 16")
	}

	// Delete it.
	rec = do(t, s, "DELETE", "/api/event?id="+url.QueryEscape(saved.ID), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %s", rec.Body.String())
	}
	rec = do(t, s, "DELETE", "/api/event?id="+url.QueryEscape(saved.ID), "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("second delete status %d, want 404", rec.Code)
	}
}

func TestPlanNeedsBaseRate(t *testing.T) {
	s := newTestServer(t)
	rec := do(t, s, "GET", "/api/plan?from=2027-01-01&to=2027-01-05", "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("plan with no base rate: status %d, want 400", rec.Code)
	}
}

func TestImportMergeThenReplace(t *testing.T) {
	s := newTestServer(t)
	csv := "name,start,end,kind,uplift_pct\nFiesta,2027-01-15,2027-01-17,festival,50\nNew Year,2027-01-01,2027-01-01,holiday,10\n"

	rec := do(t, s, "POST", "/api/calendar.csv?mode=merge", csv)
	if rec.Code != http.StatusOK {
		t.Fatalf("import: %s", rec.Body.String())
	}
	var imp importResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &imp); err != nil {
		t.Fatal(err)
	}
	if imp.Events != 2 {
		t.Errorf("after merge, events = %d, want 2", imp.Events)
	}

	// Replace with a single event.
	rec = do(t, s, "POST", "/api/calendar.csv?mode=replace", "name,start,end\nDiwali,2027-11-08,2027-11-08\n")
	if rec.Code != http.StatusOK {
		t.Fatalf("replace: %s", rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &imp)
	if imp.Events != 1 {
		t.Errorf("after replace, events = %d, want 1", imp.Events)
	}
}
