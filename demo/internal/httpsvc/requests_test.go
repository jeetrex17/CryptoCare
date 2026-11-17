package httpsvc

import (
	"cryptocare-demo/internal/audit"
	"encoding/json"
	"testing"
)

func TestReferralStagesCannotBeSkipped(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	student := token(t, srv.URL, "student")
	counsellor := token(t, srv.URL, "counsellor")
	authority := token(t, srv.URL, "authority")
	code, b := call(t, "GET", srv.URL+"/api/consent-request", student, nil)
	if code != 200 || b["request"] != nil {
		t.Fatal("case creation generated consent request")
	}
	approve := map[string]any{"case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "granted": true, "envelope": makeEnvelope("authority", "counsellor")}
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 409 {
		t.Fatal("consent without counsellor request accepted")
	}
	draft := map[string]any{"case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "authority_request_id": "request_" + testCaseID[5:], "envelope": makeEnvelope("student", "counsellor")}
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, draft)
	if code != 409 {
		t.Fatal("counsellor skipped Authority request")
	}
	for _, tok := range []string{student, counsellor} {
		code, _ = call(t, "POST", srv.URL+"/api/authority-requests", tok, map[string]any{"request_id": "request_" + testCaseID[5:], "student_id": "student", "counsellor_id": "counsellor", "message": "Request anonymous needs"})
		if code != 403 {
			t.Fatal("non Authority request accepted")
		}
	}
	code, _ = call(t, "POST", srv.URL+"/api/authority-requests", authority, map[string]any{"request_id": "request_ffffffffffffffffffffffffffffffff", "student_id": "student-3", "counsellor_id": "counsellor-2", "message": "Request anonymous needs"})
	if code != 201 {
		t.Fatal("Authority request failed")
	}
	draft["authority_request_id"] = "request_ffffffffffffffffffffffffffffffff"
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, draft)
	if code != 409 {
		t.Fatal("request addressed to another counsellor accepted")
	}
	draft["authority_request_id"] = "request_" + testCaseID[5:]
	// A real request to the owner unlocks drafting, not approval or Authority case access.
	requestConsent(t, srv.URL, testCaseID, "student", "counsellor")
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", student, draft)
	if code != 403 {
		t.Fatal("student initiated own consent request")
	}
	code, _ = call(t, "GET", srv.URL+"/api/consent-request?case_id="+testCaseID, authority, nil)
	if code != 403 {
		t.Fatal("Authority sees pending student draft")
	}
	approve["proposal_id"] = "proposal_ffffffffffffffffffffffffffffffff"
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 409 {
		t.Fatal("approval for wrong proposal accepted")
	}
	approve["proposal_id"] = "proposal_" + testCaseID[5:]
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 200 {
		t.Fatal("valid consent rejected")
	}
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, draft)
	if code != 409 {
		t.Fatal("approved proposal changed")
	}
}
func TestStudentProfileAndAssignedCounsellorBeforeCase(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	for _, tc := range []struct{ id, name, counsellor string }{{"student", "Maya Raman", "counsellor"}, {"student-2", "Arjun Shah", "counsellor"}, {"student-3", "Leena Rao", "counsellor-2"}} {
		tok := tokenWithPassword(t, srv.URL, tc.id)
		code, b := call(t, "GET", srv.URL+"/api/state", tok, nil)
		if code != 200 || b["has_case"] != false || b["assigned_counsellor"].(map[string]any)["id"] != tc.counsellor {
			t.Fatalf("assigned contact missing: %s", tc.id)
		}
		p := accountProfile(tc.id, "student")
		if p["name"] != tc.name || p["student_number"] == "" {
			t.Fatal("student profile missing")
		}
	}
}
func TestConsentDraftTamperAndRestart(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	requestConsent(t, srv.URL, testCaseID, "student", "counsellor")
	srv.Close()
	srv2 := reopen(t, db)
	code, b := call(t, "GET", srv2.URL+"/api/consent-request", token(t, srv2.URL, "student"), nil)
	if code != 200 || b["request"] == nil {
		t.Fatal("pending draft lost on restart")
	}
	srv2.Close()
	rewriteJournal(t, db, func(j map[string]any) {
		j["consent_requests"].(map[string]any)[testCaseID].(map[string]any)["envelope_json"] = "{}"
	})
	srv3 := reopen(t, db)
	defer srv3.Close()
	_, b = call(t, "GET", srv3.URL+"/api/audit", token(t, srv3.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != false {
		t.Fatal("draft tamper undetected")
	}
}

func TestAuthorityRequestAloneDoesNotPromptStudent(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	code, _ := call(t, "POST", srv.URL+"/api/authority-requests", token(t, srv.URL, "authority"), map[string]any{"request_id": "request_" + testCaseID[5:], "student_id": "student", "counsellor_id": "counsellor", "message": "Please obtain permission for a support update."})
	if code != 201 {
		t.Fatal("setup")
	}
	code, b := call(t, "GET", srv.URL+"/api/consent-request", token(t, srv.URL, "student"), nil)
	if code != 200 || b["request"] != nil {
		t.Fatal("Authority request directly prompted student")
	}
	_, b = call(t, "GET", srv.URL+"/api/authority-requests", tokenWithPassword(t, srv.URL, "counsellor-2"), nil)
	if len(b["requests"].([]any)) != 0 {
		t.Fatal("another counsellor sees request")
	}
}

func TestLegacyUnrequestedApprovalRequiresNewFlow(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	srv.Close()
	env, _ := json.Marshal(makeEnvelope("authority", "counsellor"))
	rewriteJournal(t, db, func(j map[string]any) {
		j["consent"].(map[string]any)[testCaseID] = true
		j["approved_referrals"] = map[string]any{testCaseID: string(env)}
		events := j["audit_events"].([]any)
		prev := events[len(events)-1].(map[string]any)["event_hash"].(string)
		e := audit.NewEvent(len(events)+1, "REFERRAL_CONSENT_GRANTED", testCaseID, "", "student", hashEnvelope(string(env)), prev)
		j["audit_events"] = append(events, e)
	})
	srv2 := reopen(t, db)
	defer srv2.Close()
	code, _ := call(t, "POST", srv2.URL+"/api/referral", token(t, srv2.URL, "counsellor"), map[string]any{"case_id": testCaseID, "envelope": json.RawMessage(env)})
	if code != 409 {
		t.Fatal("legacy requestless consent released")
	}
	requestConsent(t, srv2.URL, testCaseID, "student", "counsellor")
	_, b := call(t, "GET", srv2.URL+"/api/state", token(t, srv2.URL, "student"), nil)
	if b["consent"].(map[string]any)["granted"] != false {
		t.Fatal("legacy consent carried into new draft")
	}
	_, b = call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("legacy upgrade audit invalid")
	}
}

func TestDraftRevisionRequiresFreshConsentAndKeepsHistory(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	requestConsent(t, srv.URL, testCaseID, "student", "counsellor")
	counsellor, student := token(t, srv.URL, "counsellor"), token(t, srv.URL, "student")
	old := "proposal_" + testCaseID[5:]
	next := "proposal_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	request := map[string]any{"case_id": testCaseID, "proposal_id": next, "replaces_proposal_id": old, "authority_request_id": "request_" + testCaseID[5:], "envelope": makeEnvelope("student", "counsellor")}
	for _, tok := range []string{student, token(t, srv.URL, "authority"), tokenWithPassword(t, srv.URL, "counsellor-2")} {
		code, _ := call(t, "POST", srv.URL+"/api/consent-request", tok, request)
		if code != 403 && code != 404 {
			t.Fatalf("wrong account revised: %d", code)
		}
	}
	code, _ := call(t, "POST", srv.URL+"/api/consent-request", counsellor, request)
	if code != 201 {
		t.Fatalf("pending revision rejected: %d", code)
	}
	approve := map[string]any{"case_id": testCaseID, "proposal_id": old, "granted": true, "envelope": makeEnvelope("authority", "counsellor")}
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 409 {
		t.Fatal("stale student approval accepted")
	}
	request["proposal_id"] = "proposal_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, request)
	if code != 409 {
		t.Fatal("stale editor overwrote revision")
	}
	approve["proposal_id"] = next
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 200 {
		t.Fatal("fresh consent rejected")
	}
	request["replaces_proposal_id"] = next
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, request)
	if code != 409 {
		t.Fatal("approved response changed")
	}
	approve["granted"] = false
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 200 {
		t.Fatal("revoke rejected")
	}
	request["proposal_id"] = old
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, request)
	if code != 409 {
		t.Fatal("archived proposal identity reused")
	}
	request["proposal_id"] = "proposal_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, request)
	if code != 201 {
		t.Fatal("revoked response could not be revised")
	}
	code, _ = call(t, "POST", srv.URL+"/api/referral", counsellor, map[string]any{"case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 403 {
		t.Fatalf("release without fresh consent returned %d", code)
	}
	srv.Close()
	srv = reopen(t, db)
	defer srv.Close()
	student, counsellor = token(t, srv.URL, "student"), token(t, srv.URL, "counsellor")
	_, b := call(t, "GET", srv.URL+"/api/consent-request", student, nil)
	if b["request"].(map[string]any)["proposal_id"] != request["proposal_id"] {
		t.Fatal("revision lost on restart")
	}
	_, b = call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("revision history invalid")
	}
	approve["proposal_id"] = request["proposal_id"]
	approve["granted"] = true
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 200 {
		t.Fatal("revised approval rejected")
	}
	code, _ = call(t, "POST", srv.URL+"/api/referral", counsellor, map[string]any{"case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 201 {
		t.Fatalf("release failed %d", code)
	}
	request["replaces_proposal_id"] = request["proposal_id"]
	request["proposal_id"] = "proposal_cccccccccccccccccccccccccccccccc"
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, request)
	if code != 409 {
		t.Fatal("released response changed")
	}
}

func TestAuthorityRequestProgressDoesNotExposePendingContent(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	authority, counsellor, student := token(t, srv.URL, "authority"), token(t, srv.URL, "counsellor"), token(t, srv.URL, "student")
	rid := "request_" + testCaseID[5:]
	code, _ := call(t, "POST", srv.URL+"/api/authority-requests", authority, map[string]any{"request_id": rid, "student_id": "student", "message": "Purpose-specific support request"})
	if code != 201 {
		t.Fatal("request setup")
	}
	check := func(want string, released bool) {
		t.Helper()
		_, b := call(t, "GET", srv.URL+"/api/authority-requests", authority, nil)
		r := b["requests"].([]any)[0].(map[string]any)
		if r["status"] != want {
			t.Fatalf("status %v want %s", r["status"], want)
		}
		for _, key := range []string{"envelope", "proposal_id", "case_id", "consent"} {
			if _, ok := r[key]; ok {
				t.Fatal("pending detail exposed", key)
			}
		}
		_, hasCase := r["released_case_id"]
		if hasCase != released {
			t.Fatal("case association exposed before release")
		}
	}
	check("requested", false)
	pid := "proposal_" + testCaseID[5:]
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, map[string]any{"case_id": testCaseID, "proposal_id": pid, "authority_request_id": rid, "envelope": makeEnvelope("student", "counsellor")})
	if code != 201 {
		t.Fatal("draft setup")
	}
	check("awaiting_consent", false)
	approve := map[string]any{"case_id": testCaseID, "proposal_id": pid, "granted": true, "envelope": makeEnvelope("authority", "counsellor")}
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, approve)
	if code != 200 {
		t.Fatal("consent setup")
	}
	check("approved", false)
	approve["granted"] = false
	call(t, "POST", srv.URL+"/api/consent", student, approve)
	check("awaiting_consent", false)
	approve["granted"] = true
	call(t, "POST", srv.URL+"/api/consent", student, approve)
	call(t, "POST", srv.URL+"/api/referral", counsellor, map[string]any{"case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	check("released", true)
	code, _ = call(t, "GET", srv.URL+"/api/authority-requests", student, nil)
	if code != 403 {
		t.Fatal("student read Authority directory")
	}
	_, b := call(t, "GET", srv.URL+"/api/session", student, nil)
	if b["profile"].(map[string]any)["name"] != "Maya Raman" {
		t.Fatal("resume profile must be server derived")
	}
}
