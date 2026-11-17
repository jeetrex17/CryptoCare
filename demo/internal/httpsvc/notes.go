package httpsvc

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"cryptocare-demo/internal/store"
)

var noteIDRe = regexp.MustCompile(`^note_[0-9a-f]{32}$`)

// addNote implements POST /api/notes (contract v0.1.2): a counsellor
// appends an encrypted session note. The session date and text live
// inside the encrypted payload {date, text}; the server never sees
// either, and no date appears in API plaintext, store metadata, or
// audit. Append-only: no edit or delete route exists.
func (s *Service) addNote(w http.ResponseWriter, r *http.Request, role string) {
	if role != "counsellor" {
		writeErr(w, 403, "counsellor only")
		return
	}
	b, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		CaseID   string          `json:"case_id"`
		NoteID   string          `json:"note_id"`
		Envelope json.RawMessage `json:"envelope"`
	}
	if !decode(w, b, &req) {
		return
	}
	if !noteIDRe.MatchString(req.NoteID) {
		writeErr(w, 400, "note_id must be note_ plus 32 lowercase random hex characters")
		return
	}
	if len(req.Envelope) == 0 {
		writeErr(w, 400, "envelope required")
		return
	}
	if !s.ownsCase(w, r, role, req.CaseID) {
		return
	}
	c, _ := s.st.GetCase(req.CaseID)
	// Same envelope shape and exact recipient set as the case envelope;
	// the browser uses a fresh AES key and IV per note.
	if err := validateEnvelope(req.Envelope, c.StudentID, c.CounsellorID); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	envJSON := string(req.Envelope)
	ev, err := s.st.AddNote(req.CaseID, req.NoteID, envJSON, role, hashEnvelope(envJSON))
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "no matching case")
		return
	case errors.Is(err, store.ErrConflict):
		writeErr(w, 409, "duplicate note_id")
		return
	case err != nil:
		writeErr(w, 500, "internal server error")
		return
	}
	writeJSON(w, 201, map[string]any{"event": ev})
}

// listNotes implements GET /api/notes?case_id=X: the student and the
// counsellor read the case's note envelopes in creation order. No date
// query or filter: the browser groups decrypted notes by date. The
// authority never receives note envelopes or wrapped keys.
func (s *Service) listNotes(w http.ResponseWriter, r *http.Request, role string) {
	if role != "student" && role != "counsellor" {
		writeErr(w, 403, "student and counsellor only")
		return
	}
	caseID := r.URL.Query().Get("case_id")
	if caseID == "" {
		writeErr(w, 400, "case_id is required")
		return
	}
	if !s.ownsCase(w, r, role, caseID) {
		return
	}
	type noteView struct {
		CaseID   string          `json:"case_id"`
		NoteID   string          `json:"note_id"`
		Envelope json.RawMessage `json:"envelope"`
	}
	views := []noteView{}
	for _, n := range s.st.NotesByCase(caseID) {
		views = append(views, noteView{CaseID: n.CaseID, NoteID: n.NoteID, Envelope: json.RawMessage(n.EnvelopeJSON)})
	}
	writeJSON(w, 200, map[string]any{"notes": views})
}
