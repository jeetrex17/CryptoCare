// Package httpsvc implements the CryptoCare demo policy service per HTTP
// contract v0.1. Ciphertext-only storage; browser WebCrypto owns all
// encryption; audit is a simulated local hash chain persisted with the
// store (never Fabric); identity is a labeled demo role-picker harness.
package httpsvc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cryptocare-demo/internal/audit"
	"cryptocare-demo/internal/session"
	"cryptocare-demo/internal/store"
)

const maxBody = 200 * 1024 // 200 KiB per contract

var caseIDRe = regexp.MustCompile(`^case_[0-9a-f]{32}$`)

type Service struct {
	st           *store.Store
	sessions     *session.Manager
	webDir       string
	logins       *loginTable
	publicEnable bool
	keys         map[string]keyFixture
}

// New builds the service. The public chain view (contract v0.1.2) is
// enabled only when bindAddr is loopback; otherwise the route does not
// exist (fail closed).
func New(st *store.Store, webDir, bindAddr string) *Service {
	return &Service{st: st, sessions: session.NewManager(), webDir: webDir, logins: newLoginTable(), publicEnable: isLoopbackBind(bindAddr)}
}

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/demo-session", func(w http.ResponseWriter, r *http.Request) { writeErr(w, 404, "role switching is disabled; sign in") })
	mux.HandleFunc("/api/session", s.auth(s.sessionInfo))
	mux.HandleFunc("/api/logout", s.auth(s.logout))
	mux.HandleFunc("/api/keys/public", s.auth(s.publicKeys))
	mux.HandleFunc("/api/keys/me", s.auth(s.ownKey))
	mux.HandleFunc("/api/login", s.login)
	mux.HandleFunc("/api/state", s.auth(s.state))
	mux.HandleFunc("/api/case", s.auth(s.caseHandler))
	mux.HandleFunc("/api/consent", s.auth(s.consent))
	mux.HandleFunc("/api/referral", s.auth(s.referral))
	mux.HandleFunc("/api/notes", s.auth(s.notesHandler))
	mux.HandleFunc("/api/audit", s.auth(s.auditHandler))
	mux.HandleFunc("/api/storage", s.auth(s.storage))
	if s.publicEnable {
		mux.HandleFunc("/api/public/chain", s.publicChain)
	}
	mux.HandleFunc("/", s.static)
	return mux
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Service) auth(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			writeErr(w, 401, "missing bearer token")
			return
		}
		role, ok := s.sessions.Role(strings.TrimPrefix(h, "Bearer "))
		if !ok {
			writeErr(w, 401, "invalid token")
			return
		}
		next(w, r, role)
	}
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, 400, "request too large or unreadable")
		return nil, false
	}
	return b, true
}

func decode(w http.ResponseWriter, b []byte, v any) bool {
	if err := json.Unmarshal(b, v); err != nil {
		writeErr(w, 400, "malformed JSON")
		return false
	}
	return true
}

// hasMatchingEvent reports whether the chain contains an event of the
// given type whose recorded ciphertext hash equals the record's current
// envelope hash.
func hasMatchingEvent(events []audit.Event, eventType, hash string) bool {
	for _, e := range events {
		if e.EventType == eventType && e.CiphertextHash == hash {
			return true
		}
	}
	return false
}

// hashEnvelope is SHA-256 hex over the exact stored serialized envelope
// JSON bytes (contract v0.1 audit semantics).
func hashEnvelope(rawJSON string) string {
	sum := sha256.Sum256([]byte(rawJSON))
	return hex.EncodeToString(sum[:])
}

// --- routes ---

func (s *Service) state(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "GET only")
		return
	}
	hasCase := false
	var caseID *string
	if c, err := s.st.GetCase(); err == nil {
		hasCase = true
		id := c.CaseID
		caseID = &id
	}
	granted := false
	if caseID != nil {
		granted = s.st.Consent(*caseID)
	}
	hasReferral := false
	if caseID != nil {
		hasReferral = s.st.HasReferralFor(*caseID)
	}
	writeJSON(w, 200, map[string]any{
		"role":         role,
		"has_case":     hasCase,
		"has_referral": hasReferral,
		"consent": map[string]any{
			"granted": granted,
			"case_id": caseID,
		},
	})
}

func (s *Service) caseHandler(w http.ResponseWriter, r *http.Request, role string) {
	switch r.Method {
	case http.MethodPost:
		if role != "counsellor" {
			writeErr(w, 403, "only a counsellor creates the case")
			return
		}
		b, ok := readBody(w, r)
		if !ok {
			return
		}
		var req struct {
			CaseID   string          `json:"case_id"`
			Envelope json.RawMessage `json:"envelope"`
		}
		if !decode(w, b, &req) {
			return
		}
		if !caseIDRe.MatchString(req.CaseID) {
			writeErr(w, 400, "case_id must be case_ plus 32 hex characters")
			return
		}
		if len(req.Envelope) == 0 {
			writeErr(w, 400, "envelope required")
			return
		}
		if err := validateEnvelope(req.Envelope, "student", "counsellor"); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		envJSON := string(req.Envelope)
		ev, err := s.st.CreateCase(req.CaseID, envJSON, role, hashEnvelope(envJSON))
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, 409, "a case already exists for this presentation")
			return
		}
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 201, map[string]any{"event": ev})
	case http.MethodGet:
		if role != "student" && role != "counsellor" {
			writeErr(w, 403, "only the student or counsellor reads the case")
			return
		}
		rec, err := s.st.GetCase()
		if err != nil {
			writeErr(w, 404, "no case")
			return
		}
		writeJSON(w, 200, map[string]any{
			"case_id":  rec.CaseID,
			"envelope": json.RawMessage(rec.EnvelopeJSON),
		})
	default:
		writeErr(w, 405, "GET or POST")
	}
}

func (s *Service) consent(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "POST only")
		return
	}
	if role != "student" {
		writeErr(w, 403, "only the student sets consent")
		return
	}
	b, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		CaseID  string `json:"case_id"`
		Granted bool   `json:"granted"`
	}
	if !decode(w, b, &req) {
		return
	}
	ev, err := s.st.SetConsent(req.CaseID, req.Granted, role)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "no matching case")
		return
	case errors.Is(err, store.ErrReleased):
		writeErr(w, 409, "referral already released: an already delivered or decrypted referral cannot be recalled")
		return
	case err != nil:
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"consent": map[string]any{"granted": req.Granted, "case_id": req.CaseID},
		"event":   ev,
	})
}

func (s *Service) referral(w http.ResponseWriter, r *http.Request, role string) {
	switch r.Method {
	case http.MethodPost:
		if role != "counsellor" {
			writeErr(w, 403, "only the counsellor publishes the referral")
			return
		}
		b, ok := readBody(w, r)
		if !ok {
			return
		}
		var req struct {
			CaseID   string          `json:"case_id"`
			Envelope json.RawMessage `json:"envelope"`
		}
		if !decode(w, b, &req) {
			return
		}
		if len(req.Envelope) == 0 {
			writeErr(w, 400, "envelope required")
			return
		}
		// Referral recipients are exactly authority+counsellor under a
		// different random AES key (client-side; server validates the set).
		if err := validateEnvelope(req.Envelope, "authority", "counsellor"); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		envJSON := string(req.Envelope)
		// Consent validation and the referral write are one atomic store
		// mutation: no revoke/referral race.
		ev, err := s.st.CreateReferral(req.CaseID, envJSON, role, hashEnvelope(envJSON))
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeErr(w, 404, "no matching case")
			return
		case errors.Is(err, store.ErrNoConsent):
			writeErr(w, 403, "student consent not granted")
			return
		case errors.Is(err, store.ErrConflict):
			writeErr(w, 409, "a referral already exists for this presentation")
			return
		case err != nil:
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 201, map[string]any{"event": ev})
	case http.MethodGet:
		if role != "authority" && role != "counsellor" {
			writeErr(w, 403, "only the authority or counsellor reads the referral")
			return
		}
		rec, err := s.st.GetReferral()
		if err != nil {
			writeErr(w, 404, "no referral")
			return
		}
		// T01 fix: the authority receives only case_id and the referral
		// envelope, never the case envelope or case key.
		writeJSON(w, 200, map[string]any{
			"case_id":  rec.CaseID,
			"envelope": json.RawMessage(rec.EnvelopeJSON),
		})
	default:
		writeErr(w, 405, "GET or POST")
	}
}

func (s *Service) auditHandler(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "GET only")
		return
	}
	if role != "counsellor" && role != "oversight" {
		writeErr(w, 403, "only counsellor or oversight reads the audit log")
		return
	}
	// Single-lock snapshot: records and events from one point in time.
	caseRec, refRec, notes, events := s.st.Snapshot()
	checks := audit.CheckChain(events)
	valid := true
	for _, c := range checks {
		if !c.Valid {
			valid = false
		}
	}
	caseHash, referralHash := "", ""
	caseExists, refExists := caseRec != nil, refRec != nil
	if caseExists {
		caseHash = hashEnvelope(caseRec.EnvelopeJSON)
	}
	if refExists {
		referralHash = hashEnvelope(refRec.EnvelopeJSON)
	}
	// Direction 1: every ciphertext-bearing event must have an existing
	// stored record whose CURRENT envelope hash matches. A deleted or
	// modified record is an explicit failing check, never a skip.
	for i, e := range events {
		if e.CiphertextHash == "" {
			continue
		}
		var hash string
		var exists bool
		switch e.EventType {
		case "CASE_CREATED", "CASE_UPDATED":
			hash, exists = caseHash, caseExists
		case "CASE_REFERRED":
			hash, exists = referralHash, refExists
		case "CASE_NOTE_ADDED":
			for _, n := range notes {
				if n.NoteID == e.NoteID {
					hash, exists = hashEnvelope(n.EnvelopeJSON), true
				}
			}
		default:
			continue
		}
		if !exists || hash != e.CiphertextHash {
			checks[i].Valid = false
			valid = false
		}
	}
	// Direction 2: every existing stored record must have a matching
	// successful event. A truncated or missing chain is an explicit
	// failing coverage check.
	if caseExists && !hasMatchingEvent(events, "CASE_CREATED", caseHash) {
		checks = append(checks, audit.CheckResult{Seq: "coverage-case", EventType: "CASE_CREATED", Valid: false})
		valid = false
	}
	if refExists && !hasMatchingEvent(events, "CASE_REFERRED", referralHash) {
		checks = append(checks, audit.CheckResult{Seq: "coverage-referral", EventType: "CASE_REFERRED", Valid: false})
		valid = false
	}
	// Direction 2 (notes): every stored note must have a matching
	// successful CASE_NOTE_ADDED event.
	for _, n := range notes {
		nh := hashEnvelope(n.EnvelopeJSON)
		if !hasMatchingNoteEvent(events, n.NoteID, nh) {
			checks = append(checks, audit.CheckResult{Seq: "coverage-note:" + n.NoteID, EventType: "CASE_NOTE_ADDED", Valid: false})
			valid = false
		}
	}
	writeJSON(w, 200, map[string]any{
		"events": events,
		"integrity": map[string]any{
			"valid":   valid,
			"checks":  checks,
			"adapter": audit.AdapterName,
			"warning": audit.Warning,
		},
	})
}

func (s *Service) storage(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "GET only")
		return
	}
	if role != "case-admin" {
		writeErr(w, 403, "only the case-system admin views storage")
		return
	}
	var caseView, refView any
	if c, err := s.st.GetCase(); err == nil {
		caseView = map[string]any{"case_id": c.CaseID, "envelope": json.RawMessage(c.EnvelopeJSON)}
	}
	if ref, err := s.st.GetReferral(); err == nil {
		refView = map[string]any{"case_id": ref.CaseID, "envelope": json.RawMessage(ref.EnvelopeJSON)}
	}
	noteViews := []any{}
	if c, err := s.st.GetCase(); err == nil {
		for _, n := range s.st.NotesByCase(c.CaseID) {
			noteViews = append(noteViews, map[string]any{"case_id": n.CaseID, "note_id": n.NoteID, "envelope": json.RawMessage(n.EnvelopeJSON)})
		}
	}
	writeJSON(w, 200, map[string]any{
		"case":     caseView,
		"referral": refView,
		"notes":    noteViews,
		"notice":   "ciphertext only: no raw keys, real user IDs, note dates or text, or identity stored",
	})
}

// notesHandler dispatches /api/notes by method (contract v0.1.2).
func (s *Service) notesHandler(w http.ResponseWriter, r *http.Request, role string) {
	switch r.Method {
	case http.MethodPost:
		s.addNote(w, r, role)
	case http.MethodGet:
		s.listNotes(w, r, role)
	default:
		writeErr(w, 405, "GET or POST")
	}
}

// static serves the peer-built UI from the web directory (contract v0.1).
func (s *Service) static(w http.ResponseWriter, r *http.Request) {
	if s.webDir == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	path := r.URL.Path
	if path == "/" {
		path = "/index.html"
	}
	// Serve only known presentation assets, never arbitrary adjacent files.
	switch path {
	case "/index.html", "/app.js", "/style.css", "/verify.html", "/verify.js":
	default:
		http.NotFound(w, r)
		return
	}
	clean := strings.TrimPrefix(path, "/")
	full := filepath.Join(s.webDir, clean)
	if _, err := os.Stat(full); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}
