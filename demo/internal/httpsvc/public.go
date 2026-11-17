package httpsvc

import (
	"net"

	"cryptocare-demo/internal/audit"
	"net/http"
)

// publicWarning is the exact limitation text of contract v0.1.2.
const publicWarning = "Local simulation, not Fabric or external anchoring. An administrator can rewrite both records and audit history."

// publicEvent is the redacted public view of one audit event: chain
// metadata only. No case/note IDs, actor roles, ciphertext hashes, or
// envelope material (explicit DTO, not blacklist filtering).
type publicEvent struct {
	Seq          int    `json:"seq"`
	EventType    string `json:"event_type"`
	Timestamp    string `json:"timestamp"`
	PreviousHash string `json:"previous_hash"`
	EventHash    string `json:"event_hash"`
	Adapter      string `json:"adapter"`
}

// publicCheck is the identifier-free public view of one integrity check.
// Coverage failures map to a generic category with no sequence or ID.
type publicCheck struct {
	Seq       *int   `json:"seq,omitempty"`
	EventType string `json:"event_type"`
	Valid     bool   `json:"valid"`
}

// isLoopbackBind reports whether a listen address binds loopback only.
func isLoopbackBind(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// publicChain implements GET /api/public/chain: unauthenticated, read-only
// verification of the local hash chain against the current store. The
// route is only registered when the server binds a loopback address.
func (s *Service) publicChain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "GET only")
		return
	}
	caseRec, refRec, notes, events := s.st.Snapshot()
	checks := audit.CheckChain(events)
	pubEvents := make([]publicEvent, 0, len(events))
	pubChecks := make([]publicCheck, 0, len(checks))
	valid := true
	for i, e := range events {
		pubEvents = append(pubEvents, publicEvent{
			Seq:          i + 1,
			EventType:    e.EventType,
			Timestamp:    e.Timestamp,
			PreviousHash: e.PreviousHash,
			EventHash:    e.EventHash,
			Adapter:      audit.AdapterName,
		})
		seq := i + 1
		pubChecks = append(pubChecks, publicCheck{Seq: &seq, EventType: checks[i].EventType, Valid: checks[i].Valid})
		if !checks[i].Valid {
			valid = false
		}
	}
	// Direction 1: every ciphertext-bearing event must have an existing
	// stored record whose CURRENT envelope hash matches.
	caseHash, referralHash := "", ""
	caseExists, refExists := caseRec != nil, refRec != nil
	if caseExists {
		caseHash = hashEnvelope(caseRec.EnvelopeJSON)
	}
	if refExists {
		referralHash = hashEnvelope(refRec.EnvelopeJSON)
	}
	noteHash := map[string]string{}
	for _, n := range notes {
		noteHash[n.NoteID] = hashEnvelope(n.EnvelopeJSON)
	}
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
			hash, exists = noteHash[e.NoteID]
		default:
			continue
		}
		if !exists || hash != e.CiphertextHash {
			pubChecks[i].Valid = false
			valid = false
		}
	}
	// Direction 2: every existing stored record must have a matching
	// successful event. Coverage failures map to a generic category with
	// no IDs (contract v0.1.2 redaction).
	coverageFail := false
	if caseExists && !hasMatchingEvent(events, "CASE_CREATED", caseHash) {
		coverageFail = true
	}
	if refExists && !hasMatchingEvent(events, "CASE_REFERRED", referralHash) {
		coverageFail = true
	}
	for _, n := range notes {
		if !hasMatchingNoteEvent(events, n.NoteID, noteHash[n.NoteID]) {
			coverageFail = true
		}
	}
	if coverageFail {
		pubChecks = append(pubChecks, publicCheck{EventType: "COVERAGE_CHECK", Valid: false})
		valid = false
	}
	writeJSON(w, 200, map[string]any{
		"events": pubEvents,
		"integrity": map[string]any{
			"valid":   valid,
			"checks":  pubChecks,
			"adapter": audit.AdapterName,
			"warning": publicWarning,
		},
	})
}

// hasMatchingNoteEvent reports whether the chain holds a CASE_NOTE_ADDED
// event for this note whose recorded hash equals the note's current
// envelope hash.
func hasMatchingNoteEvent(events []audit.Event, noteID, hash string) bool {
	for _, e := range events {
		if e.EventType == "CASE_NOTE_ADDED" && e.NoteID == noteID && e.CiphertextHash == hash {
			return true
		}
	}
	return false
}
