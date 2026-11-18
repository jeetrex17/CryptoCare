// Package httpsvc implements account-scoped encrypted case workflows for the local synthetic demo.
package httpsvc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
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
	mux.HandleFunc("/api/authority-students", s.auth(s.authorityStudents))
	mux.HandleFunc("/api/authority-requests", s.auth(s.authorityRequests))
	mux.HandleFunc("/api/consent-request", s.auth(s.consentRequest))
	mux.HandleFunc("/api/students", s.auth(s.studentDirectory))
	mux.HandleFunc("/api/state", s.auth(s.state))
	mux.HandleFunc("/api/case", s.auth(s.caseHandler))
	mux.HandleFunc("/api/referral-preview", s.auth(s.referralPreview))
	mux.HandleFunc("/api/consent", s.auth(s.consent))
	mux.HandleFunc("/api/referral", s.auth(s.referral))
	mux.HandleFunc("/api/notes", s.auth(s.notesHandler))
	mux.HandleFunc("/api/audit", s.auth(s.auditHandler))
	mux.HandleFunc("/api/storage", s.auth(s.storage))
	if s.publicEnable {
		mux.HandleFunc("/api/public/chain", s.publicChain)
	}
	mux.HandleFunc("/", s.static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if s.publicEnable {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			ip := net.ParseIP(host)
			if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
				writeErr(w, 403, "loopback host required")
				return
			}
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host && origin != "https://"+r.Host {
			writeErr(w, 403, "cross-origin request denied")
			return
		}
		mux.ServeHTTP(w, r)
	})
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
		id, valid := s.sessions.Account(strings.TrimPrefix(h, "Bearer "))
		if !valid {
			writeErr(w, 401, "invalid token")
			return
		}
		if r.URL.Path != "/api/logout" && r.URL.Path != "/api/session" && !strings.HasPrefix(r.URL.Path, "/api/keys/") {
			if err := s.st.CheckLedger(); err != nil {
				writeErr(w, 503, "Fabric verification unavailable; no local fallback is permitted")
				return
			}
		}
		next(w, withAccount(r, id), role)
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
	if err := unambiguousJSON(b); err != nil {
		writeErr(w, 400, "ambiguous or malformed JSON")
		return false
	}
	if err := json.Unmarshal(b, v); err != nil {
		writeErr(w, 400, "malformed JSON")
		return false
	}
	return true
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
	cs := s.visibleCases(r, role)
	rec, selected := s.selectedCase(r, role)
	var id *string
	granted, ref := false, false
	if selected {
		id = &rec.CaseID
		granted = s.st.Consent(rec.CaseID)
		ref = s.st.HasReferralFor(rec.CaseID)
	}
	views := []map[string]string{}
	for _, c := range cs {
		v := map[string]string{"case_id": c.CaseID}
		if role != "authority" || s.targetedForCase(c) {
			v["student_id"] = c.StudentID
			v["counsellor_id"] = c.CounsellorID
			for _, st := range students {
				if st.ID == c.StudentID {
					v["student_name"] = st.Name
					v["student_number"] = st.StudentNumber
				}
			}
		}
		views = append(views, v)
	}
	writeJSON(w, 200, map[string]any{"role": role, "account_id": accountID(r), "assigned_counsellor": assignedCounsellor(accountID(r)), "cases": views, "has_case": selected, "has_referral": ref, "consent": map[string]any{"granted": granted, "case_id": id}})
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
			CaseID    string          `json:"case_id"`
			StudentID string          `json:"student_id"`
			Envelope  json.RawMessage `json:"envelope"`
		}
		if !decode(w, b, &req) {
			return
		}
		if assignedTo(req.StudentID) != accountID(r) {
			writeErr(w, 403, "select an assigned student")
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
		if err := validateEnvelope(req.Envelope, req.StudentID, accountID(r)); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		envJSON := string(req.Envelope)
		ev, err := s.st.CreateCase(req.CaseID, envJSON, role, hashEnvelope(envJSON), req.StudentID, accountID(r))
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, 409, "case ID or student already has a case")
			return
		}
		if err != nil {
			writeMutationError(w, err)
			return
		}
		writeJSON(w, 201, map[string]any{"event": ev})
	case http.MethodGet:
		if role != "student" && role != "counsellor" {
			writeErr(w, 403, "only the student or counsellor reads the case")
			return
		}
		rec, ok := s.selectedCase(r, role)
		if !ok {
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
		CaseID     string          `json:"case_id"`
		ProposalID string          `json:"proposal_id"`
		Granted    *bool           `json:"granted"`
		Envelope   json.RawMessage `json:"envelope"`
	}
	if !decode(w, b, &req) {
		return
	}
	if !s.ownsCase(w, r, role, req.CaseID) {
		return
	}
	if req.Granted == nil {
		writeErr(w, 400, "granted must be an explicit boolean")
		return
	}
	c, _ := s.st.GetCase(req.CaseID)
	if *req.Granted {
		if err := validateEnvelope(req.Envelope, "authority", c.CounsellorID); err != nil {
			writeErr(w, 400, "valid approved referral envelope required")
			return
		}
	}
	ev, err := s.st.SetConsent(req.CaseID, *req.Granted, role, string(req.Envelope), req.ProposalID)
	switch {
	case errors.Is(err, store.ErrNoRequest):
		writeErr(w, 409, "the counsellor must first request consent for this proposal")
		return
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "no matching case")
		return
	case errors.Is(err, store.ErrReleased):
		writeErr(w, 409, "referral already released: an already delivered or decrypted referral cannot be recalled")
		return
	case err != nil:
		writeMutationError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{
		"consent": map[string]any{"granted": *req.Granted, "case_id": req.CaseID},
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
		if !s.ownsCase(w, r, role, req.CaseID) {
			return
		}
		// Referral recipients are exactly authority+counsellor under a
		// different random AES key (client-side; server validates the set).
		if err := validateEnvelope(req.Envelope, "authority", accountID(r)); err != nil {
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
		case errors.Is(err, store.ErrNoRequest):
			writeErr(w, 409, "no counsellor consent request")
			return
		case errors.Is(err, store.ErrNoConsent):
			writeErr(w, 403, "student consent not granted")
			return
		case errors.Is(err, store.ErrConsentMismatch):
			writeErr(w, 409, "referral differs from the student approved envelope")
			return
		case errors.Is(err, store.ErrConflict):
			writeErr(w, 409, "a referral already exists for this case")
			return
		case err != nil:
			writeMutationError(w, err)
			return
		}
		writeJSON(w, 201, map[string]any{"event": ev})
	case http.MethodGet:
		if role != "authority" && role != "counsellor" {
			writeErr(w, 403, "only the authority or counsellor reads the referral")
			return
		}
		selected, ok := s.selectedCase(r, role)
		if !ok {
			writeErr(w, 404, "no referral")
			return
		}
		rec, err := s.st.GetReferral(selected.CaseID)
		if err != nil {
			writeErr(w, 404, "no referral")
			return
		}
		// Authority receives the released response and its request reference,
		// never the confidential case envelope or case key.
		_, proposals := s.st.RequestSnapshot()
		view := map[string]any{"case_id": rec.CaseID, "envelope": json.RawMessage(rec.EnvelopeJSON)}
		if p, ok := proposals[rec.CaseID]; ok {
			view["authority_request_id"] = p.AuthorityRequestID
		}
		writeJSON(w, 200, view)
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
	if s.st.FabricEnabled() {
		s.fabricAudit(w, r, role)
		return
	}
	events, checks, valid := s.integrity()
	if role == "counsellor" {
		allowed := map[string]bool{}
		for _, c := range s.visibleCases(r, role) {
			allowed[c.CaseID] = true
		}
		filtered := []audit.Event{}
		filteredChecks := []audit.CheckResult{}
		for i, e := range events {
			if allowed[e.CaseID] {
				filtered = append(filtered, e)
				filteredChecks = append(filteredChecks, checks[i])
			}
		}
		for _, check := range checks[len(events):] {
			for id := range allowed {
				if strings.Contains(check.Seq, id) {
					filteredChecks = append(filteredChecks, check)
					break
				}
			}
		}
		events = filtered
		checks = filteredChecks
		valid = true
		for _, c := range checks {
			if !c.Valid {
				valid = false
			}
		}
	}
	writeJSON(w, 200, map[string]any{"events": events, "integrity": map[string]any{"valid": valid, "checks": checks, "adapter": audit.AdapterName, "warning": audit.Warning}})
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
	cs, rs, ns, _ := s.st.AllSnapshot()
	cases := []any{}
	refs := []any{}
	notes := []any{}
	for _, c := range cs {
		cases = append(cases, map[string]any{"case_id": c.CaseID, "envelope": json.RawMessage(c.EnvelopeJSON)})
	}
	for _, c := range rs {
		refs = append(refs, map[string]any{"case_id": c.CaseID, "envelope": json.RawMessage(c.EnvelopeJSON)})
	}
	for _, c := range ns {
		notes = append(notes, map[string]any{"case_id": c.CaseID, "note_id": c.NoteID, "envelope": json.RawMessage(c.EnvelopeJSON)})
	}
	var cv, rv any
	if len(cases) > 0 {
		cv = cases[0]
	}
	if len(refs) > 0 {
		rv = refs[0]
	}
	writeJSON(w, 200, map[string]any{"case": cv, "referral": rv, "cases": cases, "referrals": refs, "notes": notes, "notice": "ciphertext only; ownership metadata is restricted to care participants"})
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
	case "/index.html", "/app.js", "/session.js", "/style.css", "/verify.html", "/verify.js", "/fonts/inter-variable.woff2", "/fonts/source-code-pro.woff2":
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
