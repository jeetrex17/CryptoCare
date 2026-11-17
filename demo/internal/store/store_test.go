package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"cryptocare-demo/internal/audit"
)

func chainValid(events []audit.Event) bool { return audit.ChainValid(events) }

func open(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "db.json")
	s, err := Open(p)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return s, p
}

func TestCreateCaseDuplicateConflict(t *testing.T) {
	s, _ := open(t)
	if _, err := s.CreateCase("case_a", "env1", "counsellor", "h1"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := s.CreateCase("case_b", "env2", "counsellor", "h2"); !errors.Is(err, ErrConflict) {
		t.Fatalf("second case: %v", err)
	}
}

func TestReferralRequiresConsentAtomically(t *testing.T) {
	s, _ := open(t)
	s.CreateCase("case_a", "env1", "counsellor", "h1")
	if _, err := s.CreateReferral("case_a", "renv", "counsellor", "h2"); !errors.Is(err, ErrNoConsent) {
		t.Fatalf("referral without consent: %v", err)
	}
	if _, err := s.SetConsent("case_a", true, "student"); err != nil {
		t.Fatalf("consent: %v", err)
	}
	if _, err := s.CreateReferral("case_a", "renv", "counsellor", "h2"); err != nil {
		t.Fatalf("referral with consent: %v", err)
	}
	// revoke after release refused
	if _, err := s.SetConsent("case_a", false, "student"); !errors.Is(err, ErrReleased) {
		t.Fatalf("revoke after release: %v", err)
	}
}

// Concurrent consent revocation and referral creation: exactly one outcome
// is legal - referral created (consent stays granted) or consent revoked
// (referral absent). The race must never produce referral+revoked.
func TestConcurrentConsentReferralRace(t *testing.T) {
	for trial := 0; trial < 50; trial++ {
		s, _ := open(t)
		if _, err := s.CreateCase("case_a", "env1", "counsellor", "h1", "student", "counsellor"); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateAuthorityRequest(AuthorityRequest{RequestID: "request_a", StudentID: "student", CounsellorID: "counsellor", Message: "generic"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateConsentRequest(ConsentRequest{CaseID: "case_a", ProposalID: "proposal_a", AuthorityRequestID: "request_a", EnvelopeJSON: "draft"}, "counsellor"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetConsent("case_a", true, "student", "renv", "proposal_a"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var refErr, revErr error
		wg.Add(2)
		go func() { defer wg.Done(); _, refErr = s.CreateReferral("case_a", "renv", "counsellor", "h2") }()
		go func() { defer wg.Done(); _, revErr = s.SetConsent("case_a", false, "student", "", "proposal_a") }()
		wg.Wait()
		hasRef := s.HasReferralFor("case_a")
		granted := s.Consent("case_a")
		if hasRef && (refErr != nil || !errors.Is(revErr, ErrReleased)) {
			t.Fatalf("illegal released outcome: ref=%v revoke=%v", refErr, revErr)
		}
		if !hasRef && (revErr != nil || !errors.Is(refErr, ErrNoConsent)) {
			t.Fatalf("illegal revoked outcome: ref=%v revoke=%v", refErr, revErr)
		}
		if hasRef && !granted {
			t.Fatalf("trial %d: referral exists with revoked consent (refErr=%v revErr=%v)", trial, refErr, revErr)
		}
	}
}

// Flush failure must roll back in-memory state: after a failed commit the
// store behaves as if the mutation never happened.
func TestFlushFailureRollback(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "db.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	// Make the journal unwritable: replace the file with a directory so
	// the rename target is unusable.
	os.Remove(p)
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCase("case_a", "env1", "counsellor", "h1"); err == nil {
		t.Fatal("expected commit failure")
	}
	if _, err := s.GetCase(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("in-memory case survived failed commit: %v", err)
	}
	if n := len(s.AuditEvents()); n != 0 {
		t.Fatalf("audit event survived failed commit: %d", n)
	}
}

// Restart: case, referral, consent AND the audit chain persist and verify.
func TestRestartPersistsEverything(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "db.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	s.CreateCase("case_a", "env1", "counsellor", "h1")
	s.SetConsent("case_a", true, "student")
	s.CreateReferral("case_a", "renv", "counsellor", "h2")

	s2, err := Open(p)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	c, err := s2.GetCase()
	if err != nil || c.EnvelopeJSON != "env1" {
		t.Fatalf("case lost: %v", err)
	}
	if _, err := s2.GetReferral(); err != nil {
		t.Fatalf("referral lost: %v", err)
	}
	if !s2.Consent("case_a") {
		t.Fatal("consent lost")
	}
	events := s2.AuditEvents()
	if len(events) != 3 {
		t.Fatalf("audit lost: %d events", len(events))
	}
	// chain still verifies after reload
	if !chainValid(events) {
		t.Fatal("reloaded audit chain invalid")
	}
	// and the chain can still grow from the persisted head
	if _, err := s2.AddNote("case_a", "note_after_restart", "encrypted", "counsellor", "hash"); err != nil {
		t.Fatalf("append after reopen: %v", err)
	}
	if got := len(s2.AuditEvents()); got != 4 {
		t.Fatalf("append after reopen: %d events", got)
	}
}

func TestConcurrentStudentCaseUniqueness(t *testing.T) {
	s, _ := open(t)
	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for _, id := range []string{"case_a", "case_b"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, err := s.CreateCase(id, "env", "counsellor", "hash", "student", "counsellor")
			outcomes <- err
		}(id)
	}
	wg.Wait()
	close(outcomes)
	created, conflicts := 0, 0
	for err := range outcomes {
		if err == nil {
			created++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	cs, _, _, events := s.AllSnapshot()
	if created != 1 || conflicts != 1 || len(cs) != 1 || len(events) != 1 {
		t.Fatal("concurrent student case duplicate")
	}
}
