package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/weighbridge-capture-party-ledger-slip/internal/weighbridge"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin and no
// outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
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
	s.mux.HandleFunc("GET /api/party-ledger", s.handlePartyLedger)
	s.mux.HandleFunc("GET /api/reconciliation", s.handleReconciliation)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/ledger.csv", s.handleLedgerCSV)
	s.mux.HandleFunc("GET /api/reconciliation.csv", s.handleReconciliationCSV)

	s.mux.HandleFunc("POST /api/weighment", s.handleWeighment)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type stateResponse struct {
	Today        weighbridge.Date               `json:"today"`
	Now          weighbridge.Stamp              `json:"now"`
	DataFile     string                         `json:"dataFile"`
	Settings     weighbridge.Settings           `json:"settings"`
	Rows         []weighbridge.Row              `json:"rows"`
	EntryCount   int                            `json:"entryCount"`
	Verification weighbridge.VerificationStatus `json:"verification"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:    weighbridge.Today(),
		Now:      weighbridge.NowStamp(),
		DataFile: s.store.Path(),
		Rows:     []weighbridge.Row{},
	}
	s.store.Read(func(l *weighbridge.Ledger) {
		out.Settings = l.Settings
		out.Rows = l.Rows()
		out.EntryCount = len(l.Entries)
		out.Verification = l.VerificationStatus(out.Today)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePartyLedger(w http.ResponseWriter, r *http.Request) {
	var out weighbridge.PartyLedgerResult
	s.store.Read(func(l *weighbridge.Ledger) { out = l.PartyLedger() })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReconciliation(w http.ResponseWriter, r *http.Request) {
	day, err := dayParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out weighbridge.DailyReconciliation
	s.store.Read(func(l *weighbridge.Ledger) { out = l.Reconciliation(day) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var out weighbridge.ChainVerdict
	s.store.Read(func(l *weighbridge.Ledger) { out = weighbridge.VerifyChain(l.Entries) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLedgerCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="weighbridge-ledger.csv"`)
	s.store.Read(func(l *weighbridge.Ledger) { _ = weighbridge.WriteLedgerCSV(w, l) })
}

func (s *Server) handleReconciliationCSV(w http.ResponseWriter, r *http.Request) {
	day, err := dayParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="reconciliation-%s.csv"`, day))
	var recon weighbridge.DailyReconciliation
	s.store.Read(func(l *weighbridge.Ledger) { recon = l.Reconciliation(day) })
	_ = weighbridge.WriteReconciliationCSV(w, recon)
}

// ---------- writes ----------

type weighmentResponse struct {
	Entry    weighbridge.Entry `json:"entry"`
	Warnings []string          `json:"warnings"`
}

func (s *Server) handleWeighment(w http.ResponseWriter, r *http.Request) {
	var in weighbridge.Draft
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	entry, warnings, err := s.store.Append(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if warnings == nil {
		warnings = []string{}
	}
	writeJSON(w, http.StatusOK, weighmentResponse{Entry: entry, Warnings: warnings})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in weighbridge.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.UpdateSettings(in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// dayParam reads the calendar day a reconciliation is asked for. An absent or
// empty day means today, which is what an untouched date input sends.
func dayParam(r *http.Request) (string, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("day"))
	if raw == "" {
		return weighbridge.Today().String(), nil
	}
	d, err := weighbridge.ParseDate(raw)
	if err != nil {
		return "", err
	}
	if d.Zero() {
		return weighbridge.Today().String(), nil
	}
	return d.String(), nil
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
