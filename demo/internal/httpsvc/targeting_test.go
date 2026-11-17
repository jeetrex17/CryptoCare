package httpsvc

import (
	"cryptocare-demo/internal/audit"
	"cryptocare-demo/internal/store"
	"encoding/json"
	"testing"
)

func TestAuthorityTargetsEnrolledStudentAndServerDerivesCounsellor(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	auth := token(t, srv.URL, "authority")
	code, b := call(t, "GET", srv.URL+"/api/authority-students", auth, nil)
	if code != 200 || len(b["students"].([]any)) != 3 {
		t.Fatal("enrollment directory missing")
	}
	raw, _ := json.Marshal(b)
	for _, secret := range []string{"has_case", "case_id", "envelope", "consent", "notes"} {
		if containsJSONKey(raw, secret) {
			t.Fatalf("directory leaks case information: %s", secret)
		}
	}
	for _, role := range []string{"student", "counsellor", "oversight", "case-admin"} {
		code, _ := call(t, "GET", srv.URL+"/api/authority-students", token(t, srv.URL, role), nil)
		if code != 403 {
			t.Fatalf("directory role leak: %s", role)
		}
	}
	req := map[string]any{"request_id": "request_11111111111111111111111111111111", "message": "Please obtain consent for a support update."}
	for _, id := range []string{"", "unknown", "STU-9999"} {
		req["student_id"] = id
		code, _ = call(t, "POST", srv.URL+"/api/authority-requests", auth, req)
		if code != 400 {
			t.Fatalf("invalid target %s accepted", id)
		}
	}
	req["student_id"] = "STU-1044"
	req["counsellor_id"] = "counsellor"
	code, _ = call(t, "POST", srv.URL+"/api/authority-requests", auth, req)
	if code != 403 {
		t.Fatal("wrong counselor routing accepted")
	}
	delete(req, "counsellor_id")
	code, b = call(t, "POST", srv.URL+"/api/authority-requests", auth, req)
	if code != 201 {
		t.Fatalf("targeted request failed: %v", b)
	}
	got := b["request"].(map[string]any)
	if got["student_id"] != "student-3" || got["counsellor_id"] != "counsellor-2" {
		t.Fatal("server did not canonicalize target and derive counselor")
	}
	_, b = call(t, "GET", srv.URL+"/api/authority-requests", token(t, srv.URL, "counsellor"), nil)
	if len(b["requests"].([]any)) != 0 {
		t.Fatal("wrong counselor received student request")
	}
	_, b = call(t, "GET", srv.URL+"/api/authority-requests", tokenWithPassword(t, srv.URL, "counsellor-2"), nil)
	if len(b["requests"].([]any)) != 1 {
		t.Fatal("assigned counselor did not receive request")
	}
}
func containsJSONKey(raw []byte, key string) bool {
	var m map[string]any
	json.Unmarshal(raw, &m)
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
	return walk(m)
}

func TestSameCounsellorCannotUseRequestForAnotherStudent(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	const other = "case_22222222222222222222222222222222"
	code, _ := call(t, "POST", srv.URL+"/api/case", token(t, srv.URL, "counsellor"), map[string]any{"case_id": other, "student_id": "student-2", "envelope": makeEnvelope("student-2", "counsellor")})
	if code != 201 {
		t.Fatal("second student setup")
	}
	code, _ = call(t, "POST", srv.URL+"/api/authority-requests", token(t, srv.URL, "authority"), map[string]any{"request_id": "request_11111111111111111111111111111111", "student_id": "student", "message": "Please request Maya’s consent for a minimum support response."})
	if code != 201 {
		t.Fatal("request setup")
	}
	payload := map[string]any{"case_id": other, "authority_request_id": "request_11111111111111111111111111111111", "proposal_id": "proposal_11111111111111111111111111111111", "envelope": makeEnvelope("student-2", "counsellor")}
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", token(t, srv.URL, "counsellor"), payload)
	if code != 409 {
		t.Fatal("Maya request attached to Arjun case")
	}
	code, b := call(t, "GET", srv.URL+"/api/consent-request?case_id="+other, tokenWithPassword(t, srv.URL, "student-2"), nil)
	if code != 200 || b["request"] != nil {
		t.Fatal("wrong student received prompt")
	}
	payload["case_id"] = testCaseID
	payload["envelope"] = makeEnvelope("student", "counsellor")
	code, _ = call(t, "POST", srv.URL+"/api/consent-request", token(t, srv.URL, "counsellor"), payload)
	if code != 201 {
		t.Fatal("correct student request rejected")
	}
	_, b = call(t, "GET", srv.URL+"/api/state", token(t, srv.URL, "authority"), nil)
	if len(b["cases"].([]any)) != 0 {
		t.Fatal("student targeting revealed unreleased case")
	}
}

// Model a legitimate v0.4 generic request, whose old hashes omitted student_id.
func legacyGenericFixture(t *testing.T, db string) {
	t.Helper()
	rewriteJournal(t, db, func(j map[string]any) {
		rid := "request_" + testCaseID[5:]
		sourceMap := j["authority_requests"].(map[string]any)[rid].(map[string]any)
		delete(sourceMap, "student_id")
		var source store.AuthorityRequest
		raw, _ := json.Marshal(sourceMap)
		json.Unmarshal(raw, &source)
		var proposal store.ConsentRequest
		raw, _ = json.Marshal(j["consent_requests"].(map[string]any)[testCaseID])
		json.Unmarshal(raw, &proposal)
		var events []audit.Event
		raw, _ = json.Marshal(j["audit_events"])
		json.Unmarshal(raw, &events)
		prev := audit.Genesis
		for i := range events {
			e := &events[i]
			switch e.EventType {
			case "AUTHORITY_REQUEST_CREATED":
				e.CiphertextHash = store.AuthorityRequestHash(source)
			case "REFERRAL_CONSENT_REQUESTED":
				e.CiphertextHash = store.ConsentRequestHash(proposal, source)
			}
			e.PreviousHash = prev
			e.EventHash = audit.HashEvent(*e)
			prev = e.EventHash
		}
		j["audit_events"] = events
	})
}
func TestLegacyGenericDraftRequiresTargetedReissueWithoutLosingHistory(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	srv.Close()
	legacyGenericFixture(t, db)
	srv2 := reopen(t, db)
	defer srv2.Close()
	student := token(t, srv2.URL, "student")
	counsellor := token(t, srv2.URL, "counsellor")
	code, b := call(t, "GET", srv2.URL+"/api/consent-request", student, nil)
	if code != 200 || b["request"] != nil {
		t.Fatal("generic legacy draft remains approvable")
	}
	code, _ = call(t, "POST", srv2.URL+"/api/referral", counsellor, map[string]any{"case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 409 {
		t.Fatal("generic legacy approval released")
	}
	const rid = "request_33333333333333333333333333333333"
	const pid = "proposal_33333333333333333333333333333333"
	code, _ = call(t, "POST", srv2.URL+"/api/authority-requests", token(t, srv2.URL, "authority"), map[string]any{"request_id": rid, "student_id": "STU-1042", "message": "Student-specific support request"})
	if code != 201 {
		t.Fatal("targeted reissue setup")
	}
	code, _ = call(t, "POST", srv2.URL+"/api/consent-request", counsellor, map[string]any{"case_id": testCaseID, "proposal_id": pid, "authority_request_id": rid, "envelope": makeEnvelope("student", "counsellor")})
	if code != 201 {
		t.Fatal("cannot replace obsolete generic draft")
	}
	_, b = call(t, "GET", srv2.URL+"/api/state", student, nil)
	if b["consent"].(map[string]any)["granted"] != false {
		t.Fatal("old consent carried forward")
	}
	_, b = call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("archived history does not verify")
	}
	code, _ = call(t, "POST", srv2.URL+"/api/consent", student, map[string]any{"case_id": testCaseID, "proposal_id": pid, "granted": true, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 200 {
		t.Fatal("new targeted approval rejected")
	}
	createReferral(t, srv2.URL)
	_, released := call(t, "GET", srv2.URL+"/api/referral", token(t, srv2.URL, "authority"), nil)
	if released["authority_request_id"] != rid {
		t.Fatal("response source not bound to the stored request")
	}
	_, b = call(t, "GET", srv2.URL+"/api/state", token(t, srv2.URL, "authority"), nil)
	cs := b["cases"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["student_id"] != "student" {
		t.Fatal("released response not identified for requesting Authority")
	}
}
func TestHistoricalGenericReleaseIsNotRetroactivelyIdentified(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	srv.Close()
	legacyGenericFixture(t, db)
	srv2 := reopen(t, db)
	defer srv2.Close()
	auth := token(t, srv2.URL, "authority")
	code, _ := call(t, "GET", srv2.URL+"/api/referral", auth, nil)
	if code != 200 {
		t.Fatal("historical release lost")
	}
	_, b := call(t, "GET", srv2.URL+"/api/state", auth, nil)
	cs := b["cases"].([]any)
	if len(cs) != 1 || len(cs[0].(map[string]any)) != 1 {
		t.Fatal("historical anonymous case gained identity metadata")
	}
	_, b = call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("legacy hashes changed")
	}
}
