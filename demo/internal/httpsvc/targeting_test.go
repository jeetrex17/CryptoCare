package httpsvc

import (
	"cryptocare-demo/internal/audit"
	"cryptocare-demo/internal/store"
	"encoding/json"
	"testing"
)

func containsJSONKey(raw []byte, key string) bool {
	var value any
	json.Unmarshal(raw, &value)
	var walk func(any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case map[string]any:
			for k, v := range x {
				if k == key || walk(v) {
					return true
				}
			}
		case []any:
			for _, v := range x {
				if walk(v) {
					return true
				}
			}
		}
		return false
	}
	return walk(value)
}
func TestAuthorityCannotRequestOrEnumerateStudents(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	for _, role := range []string{"authority", "counsellor", "student", "oversight", "case-admin"} {
		tok := token(t, srv.URL, role)
		for _, route := range []string{"authority-students", "authority-requests"} {
			for _, method := range []string{"GET", "POST"} {
				code, b := call(t, method, srv.URL+"/api/"+route, tok, map[string]any{"student_id": "student", "message": "Reveal a student"})
				if code != 410 {
					t.Fatalf("retired endpoint %s %s: %d", method, route, code)
				}
				raw, _ := json.Marshal(b)
				for _, key := range []string{"students", "requests", "student_id", "student_number", "counsellor_id"} {
					if containsJSONKey(raw, key) {
						t.Fatal("retired endpoint leaks", key)
					}
				}
			}
		}
	}
}
func TestCounsellorStartsReferralAndAuthorityNeverReceivesStudentIdentity(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	auth := token(t, srv.URL, "authority")
	student := token(t, srv.URL, "student")
	assertPrivate := func() {
		t.Helper()
		_, b := call(t, "GET", srv.URL+"/api/state", auth, nil)
		if len(b["cases"].([]any)) != 0 {
			t.Fatal("unreleased case visible")
		}
		code, _ := call(t, "GET", srv.URL+"/api/consent-request", auth, nil)
		if code != 403 {
			t.Fatal("pending draft visible")
		}
	}
	requestConsent(t, srv.URL, testCaseID, "student", "counsellor")
	assertPrivate()
	code, b := call(t, "GET", srv.URL+"/api/consent-request", student, nil)
	if code != 200 || b["request"].(map[string]any)["legacy_identity_request"] != false {
		t.Fatal("not a counsellor initiated draft")
	}
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, map[string]any{"case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "granted": true, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 200 {
		t.Fatal("approval failed")
	}
	assertPrivate()
	createReferral(t, srv.URL)
	_, b = call(t, "GET", srv.URL+"/api/state", auth, nil)
	views := b["cases"].([]any)
	if len(views) != 1 || len(views[0].(map[string]any)) != 1 {
		t.Fatal("identity attached to released referral")
	}
	_, b = call(t, "GET", srv.URL+"/api/referral", auth, nil)
	raw, _ := json.Marshal(b)
	for _, key := range []string{"student_id", "student_name", "student_number", "counsellor_id", "authority_request_id", "message", "notes"} {
		if containsJSONKey(raw, key) {
			t.Fatal("release leaks", key)
		}
	}

}
func TestSameCounsellorStudentsCannotApproveEachOthersDraft(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	other := "case_22222222222222222222222222222222"
	counsellor := token(t, srv.URL, "counsellor")
	code, _ := call(t, "POST", srv.URL+"/api/case", counsellor, map[string]any{"case_id": other, "student_id": "student-2", "envelope": makeEnvelope("student-2", "counsellor")})
	if code != 201 {
		t.Fatal("setup")
	}
	requestConsent(t, srv.URL, testCaseID, "student", "counsellor")
	requestConsent(t, srv.URL, other, "student-2", "counsellor")
	for _, tc := range []struct {
		caseID, account, pid string
		want                 int
	}{{testCaseID, "student-2", "proposal_" + testCaseID[5:], 404}, {other, "student", "proposal_" + other[5:], 404}, {other, "student-2", "proposal_" + testCaseID[5:], 409}} {
		code, _ = call(t, "POST", srv.URL+"/api/consent", tokenWithPassword(t, srv.URL, tc.account), map[string]any{"case_id": tc.caseID, "proposal_id": tc.pid, "granted": true, "envelope": makeEnvelope("authority", "counsellor")})
		if code != tc.want {
			t.Fatalf("cross-student approval accepted: %d", code)
		}
	}
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", counsellor, map[string]any{"case_id": testCaseID, "proposal_id": "proposal_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "authority_request_id": "request_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "envelope": makeEnvelope("student", "counsellor")})
	if code != 400 {
		t.Fatal("new draft attached to retired Authority request")
	}
}

// Construct a legitimate pre-v0.7 record. Its historical commitments must stay verifiable.
func legacyIdentityFixture(t *testing.T, db string) {
	t.Helper()
	rewriteJournal(t, db, func(j map[string]any) {
		rid := "request_" + testCaseID[5:]
		source := store.AuthorityRequest{RequestID: rid, StudentID: "student", CounsellorID: "counsellor", Message: "Historical identity-based request"}
		j["authority_requests"] = map[string]any{rid: source}
		p := j["consent_requests"].(map[string]any)[testCaseID].(map[string]any)
		p["authority_request_id"] = rid
		var proposal store.ConsentRequest
		raw, _ := json.Marshal(p)
		json.Unmarshal(raw, &proposal)
		var events []audit.Event
		raw, _ = json.Marshal(j["audit_events"])
		json.Unmarshal(raw, &events)
		inserted := audit.NewEvent(2, "AUTHORITY_REQUEST_CREATED", "", rid, "authority", store.AuthorityRequestHash(source), events[0].EventHash)
		events = append(events[:1], append([]audit.Event{inserted}, events[1:]...)...)
		prev := audit.Genesis
		for i := range events {
			e := &events[i]
			e.EventID = audit.NewEvent(i+1, "", "", "", "", "", "").EventID
			if e.EventType == "REFERRAL_CONSENT_REQUESTED" {
				e.CiphertextHash = store.ConsentRequestHash(proposal, source)
			}
			e.PreviousHash = prev
			e.EventHash = audit.HashEvent(*e)
			prev = e.EventHash
		}
		j["audit_events"] = events
	})
}
func TestLegacyIdentifiedDraftMustBeRevokedAndReissued(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	srv.Close()
	legacyIdentityFixture(t, db)
	srv = reopen(t, db)
	defer srv.Close()
	c := token(t, srv.URL, "counsellor")
	student := token(t, srv.URL, "student")
	payload := map[string]any{"case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")}
	code, _ := call(t, "POST", srv.URL+"/api/referral", c, payload)
	if code != 409 {
		t.Fatal("legacy identified draft released")
	}
	code, b := call(t, "GET", srv.URL+"/api/consent-request", student, nil)
	if code != 200 || b["request"].(map[string]any)["legacy_identity_request"] != true {
		t.Fatal("legacy review missing")
	}
	const pid = "proposal_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	draft := map[string]any{"case_id": testCaseID, "proposal_id": pid, "replaces_proposal_id": "proposal_" + testCaseID[5:], "envelope": makeEnvelope("student", "counsellor")}
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", c, draft)
	if code != 409 {
		t.Fatal("approved legacy text edited")
	}
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, map[string]any{"case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "granted": false})
	if code != 200 {
		t.Fatal("legacy revocation blocked")
	}
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", c, draft)
	if code != 201 {
		t.Fatal("anonymous reissue failed")
	}
	code, _ = call(t, "POST", srv.URL+"/api/consent", student, map[string]any{"case_id": testCaseID, "proposal_id": pid, "granted": true, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 200 {
		t.Fatal("fresh consent failed")
	}
	createReferral(t, srv.URL)
	_, b = call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("historical commitments changed")
	}
}
func TestHistoricalReleaseRetainedWithoutIdentityMetadata(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	srv.Close()
	legacyIdentityFixture(t, db)
	srv = reopen(t, db)
	defer srv.Close()
	auth := token(t, srv.URL, "authority")
	code, _ := call(t, "GET", srv.URL+"/api/referral", auth, nil)
	if code != 200 {
		t.Fatal("historical release lost")
	}
	_, b := call(t, "GET", srv.URL+"/api/state", auth, nil)
	if len(b["cases"].([]any)[0].(map[string]any)) != 1 {
		t.Fatal("identity metadata exposed")
	}
	_, b = call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("historical audit invalid")
	}
}
