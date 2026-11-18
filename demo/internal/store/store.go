// Package store persists encrypted cases, account ownership, consent commitments, and a local audit chain.
//
// Durability and atomicity: the journal (records + consent + audit events)
// is rewritten on every mutation. A record mutation and its audit event
// commit in the SAME write. If the write fails, the in-memory state rolls
// back, so memory never diverges from disk.
package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cryptocare-demo/internal/audit"
)

var (
	ErrFabricUnavailable = errors.New("Fabric transaction not confirmed")
	ErrNotFound          = errors.New("store: record not found")
	ErrConflict          = errors.New("store: record already exists")
	ErrNoConsent         = errors.New("store: student consent not granted")
	ErrConsentMismatch   = errors.New("store: referral differs from student approved envelope")
	ErrNoRequest         = errors.New("store: no matching consent request")
	ErrReleased          = errors.New("store: referral already released; consent cannot be recalled")
)

// CaseRecord contains encrypted content and server-side account ownership. Envelope is the EXACT
// serialized envelope JSON the client sent; the audit ciphertext_hash is
// computed over these exact bytes.
type CaseRecord struct {
	CaseID       string    `json:"case_id"`
	EnvelopeJSON string    `json:"envelope_json"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Version      int       `json:"version"`
	StudentID    string    `json:"student_id"`
	CounsellorID string    `json:"counsellor_id"`
}

// ReferralRecord is the encrypted anonymous referral. It carries no owner
// identity; the authority receives only case_id and envelope.
type ReferralRecord struct {
	CaseID       string    `json:"case_id"`
	EnvelopeJSON string    `json:"envelope_json"`
	CreatedAt    time.Time `json:"created_at"`
}

// NoteRecord is one append-only encrypted session note (contract v0.1.2).
// The session date and text live inside the envelope ciphertext; the
// server never stores either in plaintext.
type NoteRecord struct {
	NoteID       string    `json:"note_id"`
	CaseID       string    `json:"case_id"`
	EnvelopeJSON string    `json:"envelope_json"`
	CreatedAt    time.Time `json:"created_at"`
}

type AuthorityRequest struct {
	RequestID    string `json:"request_id"`
	CounsellorID string `json:"counsellor_id"`
	Message      string `json:"message"`
	StudentID    string `json:"student_id,omitempty"`
}
type ConsentRequest struct {
	CaseID             string `json:"case_id"`
	ProposalID         string `json:"proposal_id"`
	AuthorityRequestID string `json:"authority_request_id"`
	EnvelopeJSON       string `json:"envelope_json"`
}
type file struct {
	AuthorityRequests map[string]AuthorityRequest `json:"authority_requests,omitempty"`
	ConsentRequests   map[string]ConsentRequest   `json:"consent_requests,omitempty"`

	Generation    string                    `json:"generation"`
	KeyBinding    string                    `json:"key_binding"`
	FormatVersion int                       `json:"format_version"`
	Cases         map[string]CaseRecord     `json:"cases,omitempty"`
	Referrals     map[string]ReferralRecord `json:"referrals,omitempty"`
	Case          *CaseRecord               `json:"case"`
	Referral      *ReferralRecord           `json:"referral"`
	Notes         []NoteRecord              `json:"notes"` // append-only session notes
	Approved      map[string]string         `json:"approved_referrals,omitempty"`
	Consent       map[string]bool           `json:"consent"`      // caseID -> granted
	AuditEvents   []audit.Event             `json:"audit_events"` // persisted hash chain
}

func (f *file) clone() file {
	c := *f
	c.AuthorityRequests = make(map[string]AuthorityRequest)
	for k, v := range f.AuthorityRequests {
		c.AuthorityRequests[k] = v
	}
	c.ConsentRequests = make(map[string]ConsentRequest)
	for k, v := range f.ConsentRequests {
		c.ConsentRequests[k] = v
	}
	c.Approved = make(map[string]string)
	for k, v := range f.Approved {
		c.Approved[k] = v
	}
	c.Cases = make(map[string]CaseRecord)
	for k, v := range f.Cases {
		c.Cases[k] = v
	}
	c.Referrals = make(map[string]ReferralRecord)
	for k, v := range f.Referrals {
		c.Referrals[k] = v
	}
	if f.Case != nil {
		cc := *f.Case
		c.Case = &cc
	}
	if f.Referral != nil {
		rc := *f.Referral
		c.Referral = &rc
	}
	consent := make(map[string]bool, len(f.Consent))
	for k, v := range f.Consent {
		consent[k] = v
	}
	c.Consent = consent
	events := make([]audit.Event, len(f.AuditEvents))
	copy(events, f.AuditEvents)
	c.AuditEvents = events
	notes := make([]NoteRecord, len(f.Notes))
	copy(notes, f.Notes)
	c.Notes = notes
	return c
}

type Store struct {
	mu     sync.Mutex
	path   string
	data   file
	fabric *fabricAnchor
}

func Open(path string) (*Store, error) {
	s := &Store{path: path, data: file{FormatVersion: 1, Consent: map[string]bool{}}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		id := make([]byte, 16)
		if _, err := rand.Read(id); err != nil {
			return nil, err
		}
		s.data.Generation = hex.EncodeToString(id)
		if err := s.flushLocked(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, fmt.Errorf("store: corrupt journal: %w", err)
	}
	if s.data.FormatVersion != 1 {
		return nil, fmt.Errorf("store: unsupported journal version %d", s.data.FormatVersion)
	}
	if s.data.Consent == nil {
		s.data.Consent = map[string]bool{}
	}
	return s, nil
}

func (s *Store) flushLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Clean(s.path))
}

// mutate applies fn to the journal and commits it atomically: on any error
// the in-memory state is restored to the pre-mutation snapshot.
func (s *Store) mutate(fn func(*file) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.data.clone()
	if err := fn(&s.data); err != nil {
		s.data = old
		return err
	}
	if s.fabric != nil {
		if err := s.commitFabricLocked(old); err != nil {
			s.data = old
			return fmt.Errorf("%w: %v", ErrFabricUnavailable, err)
		}
		return nil
	}
	if err := s.flushLocked(); err != nil {
		s.data = old
		return fmt.Errorf("store: commit failed, rolled back: %w", err)
	}
	return nil
}

// appendEventLocked chains the next audit event onto the journal.
func appendEventLocked(f *file, eventType, caseID, noteID, actorRole, ciphertextHash string) audit.Event {
	prev := audit.Genesis
	if n := len(f.AuditEvents); n > 0 {
		prev = f.AuditEvents[n-1].EventHash
	}
	e := audit.NewEvent(len(f.AuditEvents)+1, eventType, caseID, noteID, actorRole, ciphertextHash, prev)
	f.AuditEvents = append(f.AuditEvents, e)
	return e
}

// CreateCase commits a case and audit event atomically. Owned cases are unique per student;
// unowned records are supported only by historical store-level test fixtures.
func (s *Store) CreateCase(caseID, envelopeJSON, actorRole, ciphertextHash string, owners ...string) (audit.Event, error) {
	var ev audit.Event
	err := s.mutate(func(f *file) error {
		if len(owners) == 0 && f.Case != nil {
			return ErrConflict
		}
		if f.Cases == nil {
			f.Cases = map[string]CaseRecord{}
		}
		for _, c := range f.Cases {
			if c.CaseID == caseID || len(owners) > 0 && c.StudentID == owners[0] {
				return ErrConflict
			}
		}
		if f.Case != nil && (f.Case.CaseID == caseID || len(owners) > 0 && f.Case.StudentID == owners[0]) {
			return ErrConflict
		}
		now := time.Now().UTC()
		rec := CaseRecord{CaseID: caseID, EnvelopeJSON: envelopeJSON, CreatedAt: now, UpdatedAt: now, Version: 1}
		if len(owners) == 2 {
			rec.StudentID = owners[0]
			rec.CounsellorID = owners[1]
		}
		if f.Case == nil {
			f.Case = &rec
		} else {
			f.Cases[caseID] = rec
		}
		ev = appendEventLocked(f, "CASE_CREATED", caseID, "", actorRole, ciphertextHash)
		return nil
	})
	return ev, err
}

func (s *Store) GetCase(ids ...string) (CaseRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(ids) > 0 {
		if c, ok := findCase(&s.data, ids[0]); ok {
			return c, nil
		}
		return CaseRecord{}, ErrNotFound
	}
	if s.data.Case == nil {
		return CaseRecord{}, ErrNotFound
	}
	return *s.data.Case, nil
}

// CreateReferral validates consent and stores the referral plus its audit
// event in ONE locked mutation: a concurrent consent change cannot slip
// between the check and the write.
func (s *Store) CreateReferral(caseID, envelopeJSON, actorRole, ciphertextHash string) (audit.Event, error) {
	var ev audit.Event
	err := s.mutate(func(f *file) error {
		c, ok := findCase(f, caseID)
		if !ok {
			return ErrNotFound
		}
		if _, ok := findReferral(f, caseID); ok {
			return ErrConflict
		}
		if approved, ok := f.Approved[caseID]; (ok && approved != envelopeJSON) || (!ok && f.Consent[caseID] && c.StudentID != "") {
			return ErrConsentMismatch
		}
		if c.StudentID != "" {
			if p, ok := f.ConsentRequests[caseID]; !ok || !requestTargetsCase(f, p, c) {
				return ErrNoRequest
			}
		}
		if !f.Consent[caseID] {
			return ErrNoConsent
		}
		rec := ReferralRecord{CaseID: caseID, EnvelopeJSON: envelopeJSON, CreatedAt: time.Now().UTC()}
		if f.Referral == nil {
			f.Referral = &rec
		} else {
			if f.Referrals == nil {
				f.Referrals = map[string]ReferralRecord{}
			}
			f.Referrals[caseID] = rec
		}
		ev = appendEventLocked(f, "CASE_REFERRED", caseID, "", actorRole, ciphertextHash)
		return nil
	})
	return ev, err
}

func (s *Store) GetReferral(ids ...string) (ReferralRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(ids) > 0 {
		if c, ok := findReferral(&s.data, ids[0]); ok {
			return c, nil
		}
		return ReferralRecord{}, ErrNotFound
	}
	if s.data.Referral == nil {
		return ReferralRecord{}, ErrNotFound
	}
	return *s.data.Referral, nil
}

func (s *Store) HasReferralFor(caseID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := findReferral(&s.data, caseID)
	return ok
}

// Consent returns whether consent is granted for a case (starts false).
func (s *Store) Consent(caseID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Consent[caseID]
}

// SetConsent sets the consent flag and records the consent audit event in
// one atomic mutation. Revoking after the referral exists is refused
// (ErrReleased): an already delivered referral cannot be recalled.
func (s *Store) SetConsent(caseID string, granted bool, actorRole string, envelopes ...string) (audit.Event, error) {
	var ev audit.Event
	err := s.mutate(func(f *file) error {
		if _, ok := findCase(f, caseID); !ok {
			return ErrNotFound
		}
		if _, released := findReferral(f, caseID); released {
			return ErrReleased
		}
		c, _ := findCase(f, caseID)
		if c.StudentID != "" {
			proposal, ok := f.ConsentRequests[caseID]
			if !ok || !requestTargetsCase(f, proposal, c) || len(envelopes) != 2 || envelopes[1] != proposal.ProposalID {
				return ErrNoRequest
			}
		}
		if granted && c.StudentID != "" && (len(envelopes) < 1 || envelopes[0] == "") {
			return ErrConsentMismatch
		}
		if f.Approved == nil {
			f.Approved = map[string]string{}
		}
		hash := ""
		if granted && len(envelopes) > 0 {
			f.Approved[caseID] = envelopes[0]
			h := sha256.Sum256([]byte(envelopes[0]))
			hash = hex.EncodeToString(h[:])
		} else if !granted {
			delete(f.Approved, caseID)
		}
		f.Consent[caseID] = granted
		eventType := "REFERRAL_CONSENT_GRANTED"
		if !granted {
			eventType = "REFERRAL_CONSENT_REVOKED"
		}
		ev = appendEventLocked(f, eventType, caseID, "", actorRole, hash)
		return nil
	})
	return ev, err
}

// AuditEvents returns the persisted chain.
func (s *Store) AuditEvents() []audit.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]audit.Event, len(s.data.AuditEvents))
	copy(out, s.data.AuditEvents)
	return out
}

// AddNote appends one session note and its CASE_NOTE_ADDED audit event in
// ONE locked mutation (contract v0.1.2). ErrNotFound when the case does
// not exist, ErrConflict on a duplicate note_id: no event is appended in
// either case.
func (s *Store) AddNote(caseID, noteID, envelopeJSON, actorRole, ciphertextHash string) (audit.Event, error) {
	var ev audit.Event
	err := s.mutate(func(f *file) error {
		if _, ok := findCase(f, caseID); !ok {
			return ErrNotFound
		}
		for _, n := range f.Notes {
			if n.NoteID == noteID {
				return ErrConflict
			}
		}
		f.Notes = append(f.Notes, NoteRecord{NoteID: noteID, CaseID: caseID, EnvelopeJSON: envelopeJSON, CreatedAt: time.Now().UTC()})
		ev = appendEventLocked(f, "CASE_NOTE_ADDED", caseID, noteID, actorRole, ciphertextHash)
		return nil
	})
	return ev, err
}

// NotesByCase returns a copy of a case's notes in creation order.
func (s *Store) NotesByCase(caseID string) []NoteRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []NoteRecord{}
	for _, n := range s.data.Notes {
		if n.CaseID == caseID {
			out = append(out, n)
		}
	}
	return out
}

// Snapshot retains the legacy first-record view. Multi-case consumers must use
// AllSnapshot or VerificationSnapshot, which include every case and referral.
func (s *Store) Snapshot() (caseRec *CaseRecord, refRec *ReferralRecord, notes []NoteRecord, events []audit.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Case != nil {
		c := *s.data.Case
		caseRec = &c
	}
	if s.data.Referral != nil {
		r := *s.data.Referral
		refRec = &r
	}
	events = make([]audit.Event, len(s.data.AuditEvents))
	copy(events, s.data.AuditEvents)
	notes = make([]NoteRecord, len(s.data.Notes))
	copy(notes, s.data.Notes)
	return caseRec, refRec, notes, events
}

// KeyVaultState binds a synthetic key vault to one journal generation.
func (s *Store) KeyVaultState() (generation, binding string, hasRecords bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Generation, s.data.KeyBinding, s.data.Case != nil || len(s.data.Cases) > 0 || len(s.data.Notes) > 0 || s.data.Referral != nil || len(s.data.Referrals) > 0
}
func (s *Store) BindKeyVault(binding string) error {
	return s.mutate(func(f *file) error {
		if f.Generation == "" {
			return errors.New("legacy journal has no key generation; use --fresh")
		}
		if f.KeyBinding != "" && f.KeyBinding != binding {
			return errors.New("key vault does not match journal")
		}
		if f.KeyBinding == "" && (f.Case != nil || len(f.Cases) > 0 || len(f.Notes) > 0 || f.Referral != nil || len(f.Referrals) > 0) {
			return errors.New("legacy records cannot adopt new keys; use --fresh")
		}
		f.KeyBinding = binding
		return nil
	})
}

func findCase(f *file, id string) (CaseRecord, bool) {
	if f.Case != nil && f.Case.CaseID == id {
		return *f.Case, true
	}
	c, ok := f.Cases[id]
	return c, ok
}
func findReferral(f *file, id string) (ReferralRecord, bool) {
	if f.Referral != nil && f.Referral.CaseID == id {
		return *f.Referral, true
	}
	c, ok := f.Referrals[id]
	return c, ok
}

// AllSnapshot returns an immutable, single-lock view for ownership filtering and integrity checks.
func (s *Store) AllSnapshot() (cases []CaseRecord, refs []ReferralRecord, notes []NoteRecord, events []audit.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.allSnapshotLocked()
}
func (s *Store) allSnapshotLocked() (cases []CaseRecord, refs []ReferralRecord, notes []NoteRecord, events []audit.Event) {
	cases = []CaseRecord{}
	refs = []ReferralRecord{}
	if s.data.Case != nil {
		cases = append(cases, *s.data.Case)
	}
	for _, c := range s.data.Cases {
		cases = append(cases, c)
	}
	if s.data.Referral != nil {
		refs = append(refs, *s.data.Referral)
	}
	for _, r := range s.data.Referrals {
		refs = append(refs, r)
	}
	notes = append([]NoteRecord{}, s.data.Notes...)
	events = append([]audit.Event{}, s.data.AuditEvents...)
	return
}

func (s *Store) ApprovedReferral(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Approved[id]
}

func (s *Store) VerificationSnapshot() (cases []CaseRecord, refs []ReferralRecord, notes []NoteRecord, events []audit.Event, approved map[string]string, consent map[string]bool, authorityRequests map[string]AuthorityRequest, consentRequests map[string]ConsentRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cases, refs, notes, events = s.allSnapshotLocked()
	authorityRequests = map[string]AuthorityRequest{}
	consentRequests = map[string]ConsentRequest{}
	for k, v := range s.data.AuthorityRequests {
		authorityRequests[k] = v
	}
	for k, v := range s.data.ConsentRequests {
		consentRequests[k] = v
	}
	approved = map[string]string{}
	consent = map[string]bool{}
	for k, v := range s.data.Approved {
		approved[k] = v
	}
	for k, v := range s.data.Consent {
		consent[k] = v
	}
	return
}

// RequestSnapshot reads administrative requests and confidential consent drafts atomically.
func (s *Store) RequestSnapshot() (map[string]AuthorityRequest, map[string]ConsentRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := map[string]AuthorityRequest{}
	p := map[string]ConsentRequest{}
	for k, v := range s.data.AuthorityRequests {
		a[k] = v
	}
	for k, v := range s.data.ConsentRequests {
		p[k] = v
	}
	return a, p
}
func (s *Store) CreateAuthorityRequest(req AuthorityRequest) error {
	return s.mutate(func(f *file) error {
		if f.AuthorityRequests == nil {
			f.AuthorityRequests = map[string]AuthorityRequest{}
		}
		if _, ok := f.AuthorityRequests[req.RequestID]; ok {
			return ErrConflict
		}
		f.AuthorityRequests[req.RequestID] = req
		appendEventLocked(f, "AUTHORITY_REQUEST_CREATED", "", req.RequestID, "authority", AuthorityRequestHash(req))
		return nil
	})
}
func (s *Store) CreateConsentRequest(req ConsentRequest, actor string, replaces ...string) (audit.Event, error) {
	var ev audit.Event
	err := s.mutate(func(f *file) error {
		c, ok := findCase(f, req.CaseID)
		if !ok {
			return ErrNotFound
		}
		a, ok := f.AuthorityRequests[req.AuthorityRequestID]
		if !ok || a.CounsellorID != c.CounsellorID || a.StudentID != c.StudentID || a.StudentID == "" {
			return ErrNoRequest
		}
		if _, released := findReferral(f, req.CaseID); released {
			return ErrReleased
		}
		// A proposal identity is immutable, including archived revisions.
		for _, prior := range f.ConsentRequests {
			if prior.ProposalID == req.ProposalID {
				return ErrConflict
			}
		}
		if old, exists := f.ConsentRequests[req.CaseID]; exists {
			if f.AuthorityRequests[old.AuthorityRequestID].StudentID != "" {
				// Compare-and-swap prevents a stale editor overwriting a newer draft.
				if f.Consent[req.CaseID] || len(replaces) != 1 || replaces[0] != old.ProposalID || req.AuthorityRequestID != old.AuthorityRequestID {
					return ErrConflict
				}
			}
			// Retain every encrypted revision and its audit commitment.
			f.ConsentRequests[req.CaseID+":"+old.ProposalID] = old
		} else if len(replaces) > 0 && replaces[0] != "" {
			return ErrConflict
		}
		if f.ConsentRequests == nil {
			f.ConsentRequests = map[string]ConsentRequest{}
		}
		f.ConsentRequests[req.CaseID] = req
		// A v0.3 approval without an explicit request cannot silently authorize this new draft.
		delete(f.Approved, req.CaseID)
		if f.Consent[req.CaseID] {
			f.Consent[req.CaseID] = false
			appendEventLocked(f, "REFERRAL_CONSENT_REVOKED", req.CaseID, "", actor, "")
		}
		ev = appendEventLocked(f, "REFERRAL_CONSENT_REQUESTED", req.CaseID, req.ProposalID, actor, ConsentRequestHash(req, a))
		return nil
	})
	return ev, err
}

func ConsentRequestHash(req ConsentRequest, source AuthorityRequest) string {
	raw, _ := json.Marshal(struct {
		Proposal ConsentRequest
		Source   AuthorityRequest
	}{req, source})
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func AuthorityRequestHash(req AuthorityRequest) string {
	raw, _ := json.Marshal(req)
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func requestTargetsCase(f *file, p ConsentRequest, c CaseRecord) bool {
	a, ok := f.AuthorityRequests[p.AuthorityRequestID]
	return ok && a.StudentID != "" && a.StudentID == c.StudentID && a.CounsellorID == c.CounsellorID
}
