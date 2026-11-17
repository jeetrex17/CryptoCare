// Package store is the CryptoCare demo's durable ciphertext-only
// persistence (contract v0.1). One synthetic case and one referral per
// presentation. The server never sees plaintext or keys; every envelope
// is an opaque client-produced WebCrypto blob.
//
// Durability and atomicity: the journal (records + consent + audit events)
// is rewritten on every mutation. A record mutation and its audit event
// commit in the SAME write. If the write fails, the in-memory state rolls
// back, so memory never diverges from disk.
package store

import (
	"crypto/rand"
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
	ErrNotFound  = errors.New("store: record not found")
	ErrConflict  = errors.New("store: record already exists")
	ErrNoConsent = errors.New("store: student consent not granted")
	ErrReleased  = errors.New("store: referral already released; consent cannot be recalled")
)

// CaseRecord is the single encrypted case. Envelope is the EXACT
// serialized envelope JSON the client sent; the audit ciphertext_hash is
// computed over these exact bytes.
type CaseRecord struct {
	CaseID       string    `json:"case_id"`
	EnvelopeJSON string    `json:"envelope_json"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Version      int       `json:"version"`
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

type file struct {
	Generation    string          `json:"generation"`
	KeyBinding    string          `json:"key_binding"`
	FormatVersion int             `json:"format_version"`
	Case          *CaseRecord     `json:"case"`
	Referral      *ReferralRecord `json:"referral"`
	Notes         []NoteRecord    `json:"notes"`        // append-only session notes
	Consent       map[string]bool `json:"consent"`      // caseID -> granted
	AuditEvents   []audit.Event   `json:"audit_events"` // persisted hash chain
}

func (f *file) clone() file {
	c := *f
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
	mu   sync.Mutex
	path string
	data file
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

// CreateCase stores the single presentation case and its audit event
// atomically. ErrConflict on a second case.
func (s *Store) CreateCase(caseID, envelopeJSON, actorRole, ciphertextHash string) (audit.Event, error) {
	var ev audit.Event
	err := s.mutate(func(f *file) error {
		if f.Case != nil {
			return ErrConflict
		}
		now := time.Now().UTC()
		f.Case = &CaseRecord{CaseID: caseID, EnvelopeJSON: envelopeJSON, CreatedAt: now, UpdatedAt: now, Version: 1}
		ev = appendEventLocked(f, "CASE_CREATED", caseID, "", actorRole, ciphertextHash)
		return nil
	})
	return ev, err
}

func (s *Store) GetCase() (CaseRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
		if f.Case == nil || f.Case.CaseID != caseID {
			return ErrNotFound
		}
		if f.Referral != nil {
			return ErrConflict
		}
		if !f.Consent[caseID] {
			return ErrNoConsent
		}
		f.Referral = &ReferralRecord{CaseID: caseID, EnvelopeJSON: envelopeJSON, CreatedAt: time.Now().UTC()}
		ev = appendEventLocked(f, "CASE_REFERRED", caseID, "", actorRole, ciphertextHash)
		return nil
	})
	return ev, err
}

func (s *Store) GetReferral() (ReferralRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.Referral == nil {
		return ReferralRecord{}, ErrNotFound
	}
	return *s.data.Referral, nil
}

func (s *Store) HasReferralFor(caseID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Referral != nil && s.data.Referral.CaseID == caseID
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
func (s *Store) SetConsent(caseID string, granted bool, actorRole string) (audit.Event, error) {
	var ev audit.Event
	err := s.mutate(func(f *file) error {
		if f.Case == nil || f.Case.CaseID != caseID {
			return ErrNotFound
		}
		if !granted && f.Referral != nil && f.Referral.CaseID == caseID {
			return ErrReleased
		}
		f.Consent[caseID] = granted
		eventType := "REFERRAL_CONSENT_GRANTED"
		if !granted {
			eventType = "REFERRAL_CONSENT_REVOKED"
		}
		ev = appendEventLocked(f, eventType, caseID, "", actorRole, "")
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
		if f.Case == nil || f.Case.CaseID != caseID {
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

// Snapshot returns the case, referral, notes, and audit chain read under
// ONE lock, so integrity verification never sees a record and its event
// from different points in time.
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
	return s.data.Generation, s.data.KeyBinding, s.data.Case != nil || len(s.data.Notes) > 0 || s.data.Referral != nil
}
func (s *Store) BindKeyVault(binding string) error {
	return s.mutate(func(f *file) error {
		if f.Generation == "" {
			return errors.New("legacy journal has no key generation; use --fresh")
		}
		if f.KeyBinding != "" && f.KeyBinding != binding {
			return errors.New("key vault does not match journal")
		}
		if f.KeyBinding == "" && (f.Case != nil || len(f.Notes) > 0 || f.Referral != nil) {
			return errors.New("legacy records cannot adopt new keys; use --fresh")
		}
		f.KeyBinding = binding
		return nil
	})
}
