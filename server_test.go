package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/weighbridge-capture-party-ledger-slip/internal/weighbridge"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "log.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui), store
}

func do(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshalling: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestServerServesTheEmbeddedInterface(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := do(t, srv, http.MethodGet, "/", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Fatalf("GET / = %d: %q", rec.Code, rec.Body.String())
	}
	for _, h := range []string{"X-Content-Type-Options", "Referrer-Policy", "Cache-Control"} {
		if rec.Header().Get(h) == "" {
			t.Errorf("%s is not set", h)
		}
	}
}

func TestWeighmentCaptureAndState(t *testing.T) {
	srv, store := newTestServer(t)

	rec := do(t, srv, http.MethodPost, "/api/weighment", weighbridge.Draft{
		Party: "Acme Steels", Vehicle: "KA01AB1234", Material: "MS scrap", Direction: "in",
		Gross: "26,340", Tare: "9340", WeighedAt: "2026-12-29T09:00",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/weighment = %d: %s", rec.Code, rec.Body)
	}
	saved := decode[weighmentResponse](t, rec)
	if saved.Entry.NetKg() != 17000 {
		t.Fatalf("net = %d, want 17000 (comma in the gross was read as a grouping)", saved.Entry.NetKg())
	}
	if saved.Entry.Hash == "" || saved.Entry.Seq != 1 {
		t.Fatalf("entry not sealed/sequenced: %+v", saved.Entry)
	}

	// On disk, not just in memory.
	reopened, err := OpenStore(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(l *weighbridge.Ledger) {
		if len(l.Entries) != 1 {
			t.Fatalf("the reopened file holds %d entries", len(l.Entries))
		}
	})

	state := decode[stateResponse](t, do(t, srv, http.MethodGet, "/api/state", nil))
	if state.EntryCount != 1 || len(state.Rows) != 1 || !state.Rows[0].Effective {
		t.Fatalf("state = %+v", state)
	}
	if state.Today.Zero() || state.Now == "" {
		t.Fatal("state carries no today / now")
	}
}

func TestWeighmentRefusesSwappedWeights(t *testing.T) {
	srv, _ := newTestServer(t)
	for _, d := range []weighbridge.Draft{
		{Party: "A", Vehicle: "B", Direction: "in", Gross: "9000", Tare: "12000", WeighedAt: "2026-12-29T09:00"},
		{Party: "A", Vehicle: "B", Direction: "in", Gross: "12.5", Tare: "4", WeighedAt: "2026-12-29T09:00"},
		{Party: "", Vehicle: "B", Direction: "in", Gross: "12000", Tare: "4000", WeighedAt: "2026-12-29T09:00"},
		{Party: "A", Vehicle: "", Direction: "in", Gross: "12000", Tare: "4000", WeighedAt: "2026-12-29T09:00"},
		{Party: "A", Vehicle: "B", Direction: "in", Gross: "12000", Tare: "4000", WeighedAt: "nonsense"},
	} {
		if rec := do(t, srv, http.MethodPost, "/api/weighment", d); rec.Code != http.StatusBadRequest {
			t.Errorf("POST %+v = %d, want 400", d, rec.Code)
		}
	}
}

func TestCorrectionThroughTheAPI(t *testing.T) {
	srv, _ := newTestServer(t)
	orig := decode[weighmentResponse](t, do(t, srv, http.MethodPost, "/api/weighment", weighbridge.Draft{
		Party: "Acme", Vehicle: "KA01", Direction: "in", Gross: "26340", Tare: "9340", WeighedAt: "2026-12-29T09:00"}))

	corr := do(t, srv, http.MethodPost, "/api/weighment", weighbridge.Draft{
		Party: "Acme", Vehicle: "KA01", Direction: "in", Gross: "27340", Tare: "9340", WeighedAt: "2026-12-29T09:00",
		Supersedes: orig.Entry.Seq, Reason: "gross re-read"})
	if corr.Code != http.StatusOK {
		t.Fatalf("correction = %d: %s", corr.Code, corr.Body)
	}

	// A correction with no reason is refused.
	noReason := do(t, srv, http.MethodPost, "/api/weighment", weighbridge.Draft{
		Party: "Acme", Vehicle: "KA01", Direction: "in", Gross: "28000", Tare: "9340", WeighedAt: "2026-12-29T09:00",
		Supersedes: 999, Reason: ""})
	if noReason.Code != http.StatusBadRequest {
		t.Errorf("a reasonless correction of a missing entry = %d, want 400", noReason.Code)
	}

	ledger := decode[weighbridge.PartyLedgerResult](t, do(t, srv, http.MethodGet, "/api/party-ledger", nil))
	if len(ledger.Lines) != 1 || ledger.Lines[0].NetKg != 18000 {
		t.Fatalf("party ledger after correction = %+v, want one line at 18000", ledger.Lines)
	}

	// The log still holds both entries; the chain still verifies.
	v := decode[weighbridge.ChainVerdict](t, do(t, srv, http.MethodGet, "/api/verify", nil))
	if !v.OK || v.Count != 2 {
		t.Fatalf("verify = %+v", v)
	}
}

func TestReconciliationEndpoint(t *testing.T) {
	srv, _ := newTestServer(t)
	post := func(d weighbridge.Draft) {
		if rec := do(t, srv, http.MethodPost, "/api/weighment", d); rec.Code != http.StatusOK {
			t.Fatalf("POST: %s", rec.Body)
		}
	}
	post(weighbridge.Draft{Party: "Acme", Vehicle: "KA01", Direction: "in", Gross: "20000", Tare: "5000", WeighedAt: "2026-12-29T09:00"})
	post(weighbridge.Draft{Party: "Acme", Vehicle: "KA01", Direction: "out", Gross: "12000", Tare: "4000", WeighedAt: "2026-12-29T15:00"})
	post(weighbridge.Draft{Party: "Zenith", Vehicle: "KA02", Direction: "in", Gross: "9000", Tare: "3000", WeighedAt: "2026-12-30T09:00"})

	r := decode[weighbridge.DailyReconciliation](t, do(t, srv, http.MethodGet, "/api/reconciliation?day=2026-12-29", nil))
	if r.Count != 2 || r.TotalNetKg != 23000 || r.InNetKg != 15000 || r.OutNetKg != 8000 {
		t.Fatalf("29 Dec = %+v", r)
	}
	// A bad day is refused.
	if rec := do(t, srv, http.MethodGet, "/api/reconciliation?day=2026-13-40", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("a bad day = %d, want 400", rec.Code)
	}
	// No day defaults to today.
	today := decode[weighbridge.DailyReconciliation](t, do(t, srv, http.MethodGet, "/api/reconciliation", nil))
	if today.Day != weighbridge.Today().String() {
		t.Errorf("default day = %q, want today", today.Day)
	}
}

func TestSettingsEndpoint(t *testing.T) {
	srv, _ := newTestServer(t)

	// Record a weighing first, so we can prove settings never touch entries.
	if rec := do(t, srv, http.MethodPost, "/api/weighment", weighbridge.Draft{
		Party: "Acme", Vehicle: "KA01", Direction: "in", Gross: "26340", Tare: "9340", WeighedAt: "2026-12-29T09:00"}); rec.Code != http.StatusOK {
		t.Fatalf("seeding: %s", rec.Body)
	}

	good := weighbridge.Settings{BusinessName: "Acme Weighbridge", Jurisdiction: "IN", DivisionKg: 20,
		CapacityKg: 60000, VerificationIntervalMonths: 12, VerifiedOn: weighbridge.MustParseDate("2026-01-10")}
	rec := do(t, srv, http.MethodPut, "/api/settings", good)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings = %d: %s", rec.Code, rec.Body)
	}
	state := decode[stateResponse](t, rec)
	if state.Settings.DivisionKg != 20 || state.Verification.State == "" {
		t.Fatalf("settings not applied: %+v", state.Settings)
	}
	if state.EntryCount != 1 || state.Rows[0].Entry.NetKg() != 17000 {
		t.Fatalf("a settings change altered the log: %+v", state.Rows)
	}

	for _, bad := range []weighbridge.Settings{
		{Jurisdiction: "US"},
		{Jurisdiction: "IN", CapacityKg: 1000, DivisionKg: 5000}, // division > capacity
		{Jurisdiction: "IN", VerificationIntervalMonths: 0},      // handled by Normalise? no, Validate refuses <1
		{Jurisdiction: "IN", VerifiedOn: weighbridge.MustParseDate("1200-01-01")},
	} {
		if rec := do(t, srv, http.MethodPut, "/api/settings", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("PUT bad settings %+v = %d, want 400", bad, rec.Code)
		}
	}
}

func TestLedgerCSVExport(t *testing.T) {
	srv, _ := newTestServer(t)
	if rec := do(t, srv, http.MethodPost, "/api/weighment", weighbridge.Draft{
		Party: "Acme", Vehicle: "KA01", Direction: "in", Gross: "26340", Tare: "9340", WeighedAt: "2026-12-29T09:00"}); rec.Code != http.StatusOK {
		t.Fatalf("seeding: %s", rec.Body)
	}
	rec := do(t, srv, http.MethodGet, "/api/ledger.csv", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ledger.csv = %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "Acme") || !strings.Contains(rec.Body.String(), "17000") {
		t.Errorf("the CSV is missing the weighing:\n%s", rec.Body.String())
	}
}

func TestBodyWithUnknownFieldIsRefused(t *testing.T) {
	srv, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/weighment",
		strings.NewReader(`{"party":"A","vehicle":"B","gross":"100","tare":"10","weighedAt":"2026-12-29T09:00","surprise":1}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown field = %d, want 400", rec.Code)
	}
}
