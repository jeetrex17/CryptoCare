package audit

import "testing"

func TestChainVerifies(t *testing.T) {
	var events []Event
	prev := Genesis
	for i, et := range []string{"CASE_CREATED", "REFERRAL_CONSENT_GRANTED", "CASE_REFERRED"} {
		e := NewEvent(i+1, et, "case_1", "", "counsellor", "ab12", prev)
		prev = e.EventHash
		events = append(events, e)
	}
	if !ChainValid(events) {
		t.Fatal("chain failed verification")
	}
	checks := CheckChain(events)
	if len(checks) != 3 {
		t.Fatalf("want 3 checks, got %d", len(checks))
	}
}

func TestTamperDetected(t *testing.T) {
	e1 := NewEvent(1, "CASE_CREATED", "case_1", "", "counsellor", "ab12", Genesis)
	e2 := NewEvent(2, "CASE_REFERRED", "case_1", "", "counsellor", "cd34", e1.EventHash)
	e1.CaseID = "case_evil"
	if ChainValid([]Event{e1, e2}) {
		t.Fatal("tampered chain verified clean")
	}
}

func TestEventIDSequence(t *testing.T) {
	e := NewEvent(1, "CASE_CREATED", "case_1", "", "counsellor", "ab12", Genesis)
	if e.EventID != "evt_000001" {
		t.Fatalf("bad event id %q", e.EventID)
	}
}
