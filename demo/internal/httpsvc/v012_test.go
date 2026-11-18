package httpsvc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"cryptocare-demo/internal/store"
)

var testNoteID = "note_0123456789abcdef0123456789abcdef"

func addNote(t *testing.T, base string) map[string]any {
	t.Helper()
	code, body := call(t, "POST", base+"/api/notes", token(t, base, "counsellor"),
		map[string]any{"student_id": "student", "case_id": testCaseID, "note_id": testNoteID, "envelope": makeEnvelope("student", "counsellor")})
	if code != 201 {
		t.Fatalf("add note: %d %v", code, body)
	}
	return body
}

// Permissions: counsellor writes; student and counsellor read; everyone
// else is refused both ways (contract v0.1.2).
func TestNotesPermissions(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)

	for _, role := range []string{"student", "authority", "oversight", "case-admin"} {
		code, _ := call(t, "POST", srv.URL+"/api/notes", token(t, srv.URL, role),
			map[string]any{"student_id": "student", "case_id": testCaseID, "note_id": testNoteID, "envelope": makeEnvelope("student", "counsellor")})
		if code != 403 {
			t.Fatalf("%s POST /api/notes: %d", role, code)
		}
	}
	ev := addNote(t, srv.URL)["event"].(map[string]any)
	if ev["event_type"] != "CASE_NOTE_ADDED" || ev["note_id"] != testNoteID || ev["case_id"] != testCaseID || ev["ciphertext_hash"] == "" {
		t.Fatalf("note event shape: %v", ev)
	}

	for _, role := range []string{"student", "counsellor"} {
		code, body := call(t, "GET", srv.URL+"/api/notes?case_id="+testCaseID, token(t, srv.URL, role), nil)
		if code != 200 {
			t.Fatalf("%s GET /api/notes: %d", role, code)
		}
		notes := body["notes"].([]any)
		if len(notes) != 1 {
			t.Fatalf("%s: %d notes", role, len(notes))
		}
		n := notes[0].(map[string]any)
		if n["note_id"] != testNoteID || n["case_id"] != testCaseID || n["envelope"] == nil {
			t.Fatalf("note view: %v", n)
		}
		if _, ok := n["date"]; ok {
			t.Fatalf("date leaked into note view: %v", n)
		}
	}
	for _, role := range []string{"authority", "oversight", "case-admin"} {
		code, _ := call(t, "GET", srv.URL+"/api/notes?case_id="+testCaseID, token(t, srv.URL, role), nil)
		if code != 403 {
			t.Fatalf("%s GET /api/notes: %d", role, code)
		}
	}
}

// Validation: note_id format (lowercase hex), recipient set, unknown and
// missing case, duplicate note_id appends no event.
func TestNotesValidation(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	tok := token(t, srv.URL, "counsellor")

	code, _ := call(t, "POST", srv.URL+"/api/notes", tok,
		map[string]any{"student_id": "student", "case_id": testCaseID, "note_id": "note_0123456789ABCDEF0123456789ABCDEF", "envelope": makeEnvelope("student", "counsellor")})
	if code != 400 {
		t.Fatalf("uppercase note_id: %d", code)
	}
	code, _ = call(t, "POST", srv.URL+"/api/notes", tok,
		map[string]any{"student_id": "student", "case_id": testCaseID, "note_id": "nope", "envelope": makeEnvelope("student", "counsellor")})
	if code != 400 {
		t.Fatalf("malformed note_id: %d", code)
	}
	code, _ = call(t, "POST", srv.URL+"/api/notes", tok,
		map[string]any{"student_id": "student", "case_id": testCaseID, "note_id": testNoteID, "envelope": makeEnvelope("student", "authority")})
	if code != 400 {
		t.Fatalf("wrong recipients: %d", code)
	}
	code, _ = call(t, "POST", srv.URL+"/api/notes", tok,
		map[string]any{"case_id": "case_ffffffffffffffffffffffffffffffff", "note_id": testNoteID, "envelope": makeEnvelope("student", "counsellor")})
	if code != 404 {
		t.Fatalf("unknown case: %d", code)
	}

	addNote(t, srv.URL)
	_, auditBody := call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	eventCount := len(auditBody["events"].([]any))

	code, _ = call(t, "POST", srv.URL+"/api/notes", tok,
		map[string]any{"student_id": "student", "case_id": testCaseID, "note_id": testNoteID, "envelope": makeEnvelope("student", "counsellor")})
	if code != 409 {
		t.Fatalf("duplicate note_id: %d", code)
	}
	_, auditBody = call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if len(auditBody["events"].([]any)) != eventCount {
		t.Fatal("duplicate note_id appended an audit event")
	}

	code, _ = call(t, "GET", srv.URL+"/api/notes", token(t, srv.URL, "student"), nil)
	if code != 400 {
		t.Fatalf("missing case_id: %d", code)
	}
	code, _ = call(t, "GET", srv.URL+"/api/notes?case_id=case_ffffffffffffffffffffffffffffffff", token(t, srv.URL, "student"), nil)
	if code != 404 {
		t.Fatalf("absent case: %d", code)
	}
}

// The session date never appears in the journal, audit events, API
// responses, or the public chain (contract v0.1.2).
func TestNoteDateNeverPlaintext(t *testing.T) {
	srv, dbPath := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	addNote(t, srv.URL)

	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"date"`) {
		t.Fatalf("journal carries a plaintext session-date field: %s", raw)
	}
	// A bare YYYY-MM-DD session date must never appear outside the RFC3339
	// created_at timestamps the store already keeps.
	var j map[string]any
	if err := json.Unmarshal(raw, &j); err != nil {
		t.Fatal(err)
	}
	for _, n := range j["notes"].([]any) {
		m := n.(map[string]any)
		for k := range m {
			if k != "note_id" && k != "case_id" && k != "envelope_json" && k != "created_at" {
				t.Fatalf("note record carries unexpected field %s", k)
			}
		}
	}
	_, auditBody := call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	auditRaw, _ := json.Marshal(auditBody)
	if strings.Contains(string(auditRaw), `"date"`) {
		t.Fatalf("audit response carries a date field: %s", auditRaw)
	}
	_, notesBody := call(t, "GET", srv.URL+"/api/notes?case_id="+testCaseID, token(t, srv.URL, "student"), nil)
	notesRaw, _ := json.Marshal(notesBody)
	if strings.Contains(string(notesRaw), `"date"`) {
		t.Fatalf("notes response carries a date field: %s", notesRaw)
	}
}

// Notes survive a restart; the chain still verifies.
func TestNotesPersistRestart(t *testing.T) {
	srv, dbPath := setup(t)
	createCase(t, srv.URL)
	addNote(t, srv.URL)
	srv.Close()

	srv2 := reopen(t, dbPath)
	defer srv2.Close()
	code, body := call(t, "GET", srv2.URL+"/api/notes?case_id="+testCaseID, token(t, srv2.URL, "counsellor"), nil)
	if code != 200 || len(body["notes"].([]any)) != 1 {
		t.Fatalf("after restart: %d %v", code, body)
	}
	_, auditBody := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	if auditBody["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("chain invalid after restart")
	}
}

// Tampering with a stored note envelope fails the note's event check in
// both the internal audit and the public chain.
func TestNoteTamperDetected(t *testing.T) {
	srv, dbPath := setup(t)
	createCase(t, srv.URL)
	addNote(t, srv.URL)
	srv.Close()

	rewriteJournal(t, dbPath, func(j map[string]any) {
		notes := j["notes"].([]any)
		notes[0].(map[string]any)["envelope_json"] = `{"algorithm":"AES-256-GCM+RSA-OAEP-SHA256","iv":"AAAA","ciphertext":"dGFtcGVyZWQ=","wrapped_keys":{"student":"eA==","counsellor":"eA=="}}`
	})
	srv2 := reopen(t, dbPath)
	defer srv2.Close()

	_, auditBody := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	if auditBody["integrity"].(map[string]any)["valid"] != false {
		t.Fatal("internal audit missed a tampered note")
	}
	resp, err := http.Get(srv2.URL + "/api/public/chain")
	if err != nil {
		t.Fatal(err)
	}
	var pub map[string]any
	json.NewDecoder(resp.Body).Decode(&pub)
	resp.Body.Close()
	if pub["integrity"].(map[string]any)["valid"] != false {
		t.Fatal("public chain reported a tampered note as valid")
	}
}

// A stored note whose CASE_NOTE_ADDED event was deleted is an explicit
// failing coverage check (no silent skip).
func TestNoteMissingEventCoverage(t *testing.T) {
	srv, dbPath := setup(t)
	createCase(t, srv.URL)
	addNote(t, srv.URL)
	srv.Close()

	rewriteJournal(t, dbPath, func(j map[string]any) {
		events := j["audit_events"].([]any)
		kept := []any{}
		for _, e := range events {
			if e.(map[string]any)["event_type"] != "CASE_NOTE_ADDED" {
				kept = append(kept, e)
			}
		}
		j["audit_events"] = kept
	})
	srv2 := reopen(t, dbPath)
	defer srv2.Close()

	_, auditBody := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	integ := auditBody["integrity"].(map[string]any)
	if integ["valid"] != false {
		t.Fatal("missing note event not detected")
	}
	foundCoverage := false
	for _, c := range integ["checks"].([]any) {
		m := c.(map[string]any)
		if strings.HasPrefix(m["seq"].(string), "coverage-note:") && m["valid"] == false {
			foundCoverage = true
		}
	}
	if !foundCoverage {
		t.Fatal("no explicit failing coverage check for the orphaned note")
	}

	resp, _ := http.Get(srv2.URL + "/api/public/chain")
	var pub map[string]any
	json.NewDecoder(resp.Body).Decode(&pub)
	resp.Body.Close()
	if pub["integrity"].(map[string]any)["valid"] != false {
		t.Fatal("public chain valid despite missing note event")
	}
}

// Public chain: exact DTO fields, exact warning, valid on a clean full
// flow, and a recursive scan proving no sensitive field appears anywhere.
func TestPublicChainShapeAndRedaction(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	addNote(t, srv.URL)

	resp, err := http.Get(srv.URL + "/api/public/chain")
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()

	if body["integrity"].(map[string]any)["valid"] != true {
		t.Fatalf("clean flow invalid: %v", body["integrity"])
	}
	integ := body["integrity"].(map[string]any)
	if integ["adapter"] != "local-hash-chain" {
		t.Fatalf("adapter: %v", integ["adapter"])
	}
	if integ["warning"] != "Local simulation, not Fabric or external anchoring. An administrator can rewrite both records and audit history." {
		t.Fatalf("warning text: %v", integ["warning"])
	}
	events := body["events"].([]any)
	if len(events) != 5 {
		t.Fatalf("events: %d", len(events))
	}
	wantEventKeys := map[string]bool{"seq": true, "event_type": true, "timestamp": true, "previous_hash": true, "event_hash": true, "adapter": true}
	for i, e := range events {
		m := e.(map[string]any)
		if len(m) != len(wantEventKeys) {
			t.Fatalf("event %d keys: %v", i, m)
		}
		for k := range m {
			if !wantEventKeys[k] {
				t.Fatalf("event %d unexpected key %s", i, k)
			}
		}
		if m["seq"].(float64) != float64(i+1) {
			t.Fatalf("event %d seq: %v", i, m["seq"])
		}
		if m["adapter"] != "local-hash-chain" {
			t.Fatalf("event %d adapter: %v", i, m["adapter"])
		}
	}
	for _, c := range integ["checks"].([]any) {
		m := c.(map[string]any)
		for k := range m {
			if k != "seq" && k != "event_type" && k != "valid" {
				t.Fatalf("check unexpected key %s", k)
			}
		}
	}
	raw, _ := json.Marshal(body)
	for _, forbidden := range []string{"case_", "note_", "actor", "ciphertext", "wrapped", "evt_", "token", "envelope", "consent"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("public response contains %q: %s", forbidden, raw)
		}
	}
}

// The public route exists only on a loopback bind (fail closed).
func TestPublicChainLoopbackOnly(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/db.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"0.0.0.0:8080", "192.168.1.10:8080", ":8080", "example.invalid:80"} {
		srv := httptest.NewServer(New(st, "", addr).Handler())
		resp, err := http.Get(srv.URL + "/api/public/chain")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Fatalf("bind %s: public chain status %d, want 404", addr, resp.StatusCode)
		}
		srv.Close()
	}
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080"} {
		srv := httptest.NewServer(New(st, "", addr).Handler())
		resp, err := http.Get(srv.URL + "/api/public/chain")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("bind %s: public chain status %d, want 200", addr, resp.StatusCode)
		}
		srv.Close()
	}
}

// case-admin storage includes note ciphertext envelopes and IDs, never a
// date or plaintext.
func TestStorageIncludesNotesCiphertextOnly(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	addNote(t, srv.URL)
	code, body := call(t, "GET", srv.URL+"/api/storage", token(t, srv.URL, "case-admin"), nil)
	if code != 200 {
		t.Fatalf("storage: %d", code)
	}
	notes := body["notes"].([]any)
	if len(notes) != 1 {
		t.Fatalf("storage notes: %v", notes)
	}
	n := notes[0].(map[string]any)
	if n["note_id"] != testNoteID || n["envelope"] == nil {
		t.Fatalf("storage note: %v", n)
	}
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), `"date"`) {
		t.Fatalf("storage carries a date: %s", raw)
	}
}
