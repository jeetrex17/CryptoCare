// Package audit retains the legacy local hash-chained journal for migration validation/reference tests.
// Runtime workflow authority and commit proofs use real Fabric. Historical description:
// the CryptoCare demo (contract v0.1: adapter = local-hash-chain, never
// Fabric, no real endorsements or org signatures). A local process
// administrator can rewrite both store and audit; this log detects silent
// alteration of recorded history but is not distributed tamper resistance.
//
// The log is pure logic here; durable persistence lives in internal/store
// so that a record mutation and its audit event commit in one write.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

const AdapterName = "local-hash-chain"

// Warning is the integrity warning returned with every audit read.
const Warning = "simulated local hash chain; not Fabric; no endorsements; a local administrator can rewrite store and audit"

// genesis is the chain's starting previous_hash.
const Genesis = "GENESIS"

// Event is one audit record (contract v0.1 field list).
type Event struct {
	EventID        string `json:"event_id"`
	CaseID         string `json:"case_id"`
	NoteID         string `json:"note_id,omitempty"` // contract v0.1.2: CASE_NOTE_ADDED only
	EventType      string `json:"event_type"`
	ActorRole      string `json:"actor_role"`
	Timestamp      string `json:"timestamp"`
	Version        int    `json:"version"`
	CiphertextHash string `json:"ciphertext_hash,omitempty"` // consent events may omit
	PreviousHash   string `json:"previous_hash"`
	EventHash      string `json:"event_hash"`
	Adapter        string `json:"adapter"`
}

// hashEvent computes SHA-256 over the canonical serialization of the event
// without its event_hash field. Go marshals struct fields in declaration
// order, so this encoding is unambiguous and stable.
func HashEvent(e Event) string {
	h := sha256.New()
	b, _ := json.Marshal(struct {
		EventID        string `json:"event_id"`
		CaseID         string `json:"case_id"`
		NoteID         string `json:"note_id,omitempty"`
		EventType      string `json:"event_type"`
		ActorRole      string `json:"actor_role"`
		Timestamp      string `json:"timestamp"`
		Version        int    `json:"version"`
		CiphertextHash string `json:"ciphertext_hash,omitempty"`
		PreviousHash   string `json:"previous_hash"`
		Adapter        string `json:"adapter"`
	}{e.EventID, e.CaseID, e.NoteID, e.EventType, e.ActorRole, e.Timestamp, e.Version, e.CiphertextHash, e.PreviousHash, e.Adapter})
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// NewEvent builds the next event in a chain. noteID is empty except for
// CASE_NOTE_ADDED events (contract v0.1.2).
func NewEvent(seq int, eventType, caseID, noteID, actorRole, ciphertextHash, prevHash string) Event {
	e := Event{
		EventID:        eventID(seq),
		CaseID:         caseID,
		NoteID:         noteID,
		EventType:      eventType,
		ActorRole:      actorRole,
		Timestamp:      time.Now().UTC().Format(time.RFC3339Nano),
		Version:        1,
		CiphertextHash: ciphertextHash,
		PreviousHash:   prevHash,
		Adapter:        AdapterName,
	}
	e.EventHash = HashEvent(e)
	return e
}

func eventID(seq int) string {
	return fmt.Sprintf("evt_%06d", seq)
}

// CheckResult is one entry of the integrity report.
type CheckResult struct {
	Seq       string `json:"seq"`
	EventType string `json:"event_type"`
	Valid     bool   `json:"valid"`
}

// CheckChain verifies the chain: each event's previous_hash links to its
// predecessor and its event_hash recomputes.
func CheckChain(events []Event) []CheckResult {
	prev := Genesis
	out := make([]CheckResult, 0, len(events))
	for i, e := range events {
		ok := e.EventID == eventID(i+1) && e.PreviousHash == prev && e.EventHash == HashEvent(e)
		out = append(out, CheckResult{Seq: e.EventID, EventType: e.EventType, Valid: ok})
		prev = e.EventHash
	}
	return out
}

// ChainValid reports whether the whole chain is intact.
func ChainValid(events []Event) bool {
	for _, c := range CheckChain(events) {
		if !c.Valid {
			return false
		}
	}
	return true
}
