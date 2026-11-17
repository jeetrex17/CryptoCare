package httpsvc

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cryptocare-demo/internal/store"
)

var testCaseID = "case_0123456789abcdef0123456789abcdef"

func setup(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "db.json")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(st, "", "127.0.0.1:0").Handler()), dbPath
}

// reopen simulates a service restart over the same journal: a fresh store
// and a fresh HTTP handler, in-memory state gone.
func reopen(t *testing.T, dbPath string) *httptest.Server {
	t.Helper()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(st, "", "127.0.0.1:0").Handler())
}

func token(t *testing.T, base, role string) string {
	t.Helper()
	resp, err := http.Post(base+"/api/login", "application/json",
		bytes.NewReader([]byte(fmt.Sprintf(`{"username":%q,"password":%q}`, role, demoPassword(role)))))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Token string `json:"token"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if out.Token == "" {
		t.Fatalf("no token for %s (status %d)", role, resp.StatusCode)
	}
	return out.Token
}

func call(t *testing.T, method, url, tok string, body any) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r, _ := http.NewRequest(method, url, rd)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func makeEnvelope(recipients ...string) map[string]any {
	keys := map[string]string{}
	for _, r := range recipients {
		keys[r] = base64.StdEncoding.EncodeToString(make([]byte, 256)) // structurally valid RSA-2048 fixture, not real crypto
	}
	return map[string]any{
		"algorithm":    "AES-256-GCM+RSA-OAEP-SHA256",
		"iv":           "MTIzNDU2Nzg5MDEy", // 12 bytes
		"ciphertext":   "Y2lwaGVydGV4dC1maXh0dXJl",
		"wrapped_keys": keys,
	}
}

func createCase(t *testing.T, base string) {
	t.Helper()
	code, body := call(t, "POST", base+"/api/case", token(t, base, "counsellor"),
		map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("student", "counsellor")})
	if code != 201 {
		t.Fatalf("create case: %d %v", code, body)
	}
}

const testProposalID = "proposal_00000000000000000000000000000001"

func requestConsent(t *testing.T, base, caseID, student, counsellor string) {
	t.Helper()
	rid := "request_" + caseID[5:]
	pid := "proposal_" + caseID[5:]
	code, b := call(t, "POST", base+"/api/authority-requests", token(t, base, "authority"), map[string]any{"request_id": rid, "student_id": student, "counsellor_id": counsellor, "message": "Please request anonymous support needs with student consent."})
	if code != 201 {
		t.Fatalf("authority request: %d %v", code, b)
	}
	code, b = call(t, "POST", base+"/api/consent-request", tokenWithPassword(t, base, counsellor), map[string]any{"case_id": caseID, "proposal_id": pid, "authority_request_id": rid, "envelope": makeEnvelope(student, counsellor)})
	if code != 201 {
		t.Fatalf("consent request: %d %v", code, b)
	}
}
func grantConsent(t *testing.T, base string) {
	t.Helper()
	requestConsent(t, base, testCaseID, "student", "counsellor")
	code, body := call(t, "POST", base+"/api/consent", token(t, base, "student"),
		map[string]any{"student_id": "student", "case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "granted": true, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 200 {
		t.Fatalf("grant consent: %d %v", code, body)
	}
}

func createReferral(t *testing.T, base string) {
	t.Helper()
	code, body := call(t, "POST", base+"/api/referral", token(t, base, "counsellor"),
		map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 201 {
		t.Fatalf("create referral: %d %v", code, body)
	}
}

// --- Contract acceptance checks ---

func TestFreshStartAuthorityCannotRead(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	code, _ := call(t, "GET", srv.URL+"/api/case", token(t, srv.URL, "authority"), nil)
	if code != 403 {
		t.Fatalf("authority read case: %d", code)
	}
	code, _ = call(t, "GET", srv.URL+"/api/referral", token(t, srv.URL, "authority"), nil)
	if code != 404 {
		t.Fatalf("authority read referral: %d", code)
	}
}

func TestRoleMintingDisabled(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	resp, _ := http.Post(srv.URL+"/api/demo-session", "application/json", bytes.NewReader([]byte(`{"role":"dean"}`)))
	if resp.StatusCode != 404 {
		t.Fatalf("role minting route: %d", resp.StatusCode)
	}
	code, _ := call(t, "GET", srv.URL+"/api/state", "", nil)
	if code != 401 {
		t.Fatalf("no token: %d", code)
	}
	code, _ = call(t, "GET", srv.URL+"/api/state", "bogus-token", nil)
	if code != 401 {
		t.Fatalf("bad token: %d", code)
	}
}

func TestCaseCreateValidateAndDuplicate(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	ctok := token(t, srv.URL, "counsellor")
	// bad case_id format
	code, _ := call(t, "POST", srv.URL+"/api/case", ctok, map[string]any{"student_id": "student", "case_id": "202303017", "envelope": makeEnvelope("student", "counsellor")})
	if code != 400 {
		t.Fatalf("student-ID-derived case id accepted: %d", code)
	}
	// wrong recipient set (T01 guard: case must not wrap for authority)
	code, _ = call(t, "POST", srv.URL+"/api/case", ctok, map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("student", "counsellor", "authority")})
	if code != 400 {
		t.Fatalf("case envelope with authority key accepted: %d", code)
	}
	// wrong algorithm label
	env := makeEnvelope("student", "counsellor")
	env["algorithm"] = "AES-CBC"
	code, _ = call(t, "POST", srv.URL+"/api/case", ctok, map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": env})
	if code != 400 {
		t.Fatalf("wrong algorithm accepted: %d", code)
	}
	// non-counsellor cannot create
	code, _ = call(t, "POST", srv.URL+"/api/case", token(t, srv.URL, "student"), map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("student", "counsellor")})
	if code != 403 {
		t.Fatalf("student created case: %d", code)
	}
	createCase(t, srv.URL)
	// duplicate -> 409, and no second CASE_CREATED event
	code, _ = call(t, "POST", srv.URL+"/api/case", ctok, map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("student", "counsellor")})
	if code != 409 {
		t.Fatalf("duplicate case: %d", code)
	}
	_, body := call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if n := len(body["events"].([]any)); n != 1 {
		t.Fatalf("failed attempt appended an event: %d events", n)
	}
}

func TestCaseReadRoles(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	for _, role := range []string{"student", "counsellor"} {
		code, body := call(t, "GET", srv.URL+"/api/case", token(t, srv.URL, role), nil)
		if code != 200 || body["case_id"] != testCaseID {
			t.Fatalf("%s read case: %d %v", role, code, body)
		}
	}
	for _, role := range []string{"authority", "oversight", "case-admin"} {
		code, _ := call(t, "GET", srv.URL+"/api/case", token(t, srv.URL, role), nil)
		if code != 403 {
			t.Fatalf("%s read case: %d", role, code)
		}
	}
}

func TestReferralGateAndRelease(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	ctok := token(t, srv.URL, "counsellor")
	// referral before the explicit request -> 409
	code, body := call(t, "POST", srv.URL+"/api/referral", ctok, map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 409 {
		t.Fatalf("referral before consent: %d %v", code, body)
	}
	// authority still 404
	code, _ = call(t, "GET", srv.URL+"/api/referral", token(t, srv.URL, "authority"), nil)
	if code != 404 {
		t.Fatalf("pre-release authority read: %d", code)
	}
	grantConsent(t, srv.URL)
	// referral with student+counsellor recipients (wrong set) -> 400
	code, _ = call(t, "POST", srv.URL+"/api/referral", ctok, map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("student", "counsellor")})
	if code != 400 {
		t.Fatalf("referral with student key accepted: %d", code)
	}
	createReferral(t, srv.URL)
	// authority reads the referral only
	code, body = call(t, "GET", srv.URL+"/api/referral", token(t, srv.URL, "authority"), nil)
	if code != 200 || body["case_id"] != testCaseID {
		t.Fatalf("authority read referral: %d %v", code, body)
	}
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "student") && !strings.Contains(string(raw), `"student"`) {
		t.Fatalf("authority response leaks: %s", raw)
	}
	// authority still cannot read the case
	code, _ = call(t, "GET", srv.URL+"/api/case", token(t, srv.URL, "authority"), nil)
	if code != 403 {
		t.Fatalf("authority read case after release: %d", code)
	}
	// duplicate referral -> 409
	code, _ = call(t, "POST", srv.URL+"/api/referral", ctok, map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 409 {
		t.Fatalf("duplicate referral: %d", code)
	}
	// revocation after release -> 409
	code, _ = call(t, "POST", srv.URL+"/api/consent", token(t, srv.URL, "student"), map[string]any{"student_id": "student", "case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "granted": false})
	if code != 409 {
		t.Fatalf("revocation after release: %d", code)
	}
}

func TestRevokeBeforeReleaseThenReferralBlocked(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	code, _ := call(t, "POST", srv.URL+"/api/consent", token(t, srv.URL, "student"), map[string]any{"student_id": "student", "case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "granted": false})
	if code != 200 {
		t.Fatalf("revoke before release: %d", code)
	}
	code, _ = call(t, "POST", srv.URL+"/api/referral", token(t, srv.URL, "counsellor"), map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 403 {
		t.Fatalf("referral after revocation: %d", code)
	}
	// grant + revoke events both in chain
	_, body := call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if n := len(body["events"].([]any)); n != 5 {
		t.Fatalf("want 5 events, got %d", n)
	}
}

func TestStorageCiphertextOnly(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	code, body := call(t, "GET", srv.URL+"/api/storage", token(t, srv.URL, "case-admin"), nil)
	if code != 200 {
		t.Fatalf("storage: %d", code)
	}
	raw, _ := json.Marshal(body)
	s := string(raw)
	if strings.Contains(s, "plaintext") || strings.Contains(s, "private") || strings.Contains(s, "202303017") {
		t.Fatalf("storage leaks: %s", s)
	}
	// other roles denied
	code, _ = call(t, "GET", srv.URL+"/api/storage", token(t, srv.URL, "authority"), nil)
	if code != 403 {
		t.Fatalf("authority read storage: %d", code)
	}
}

func TestAuditIntegrityAndContents(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	code, body := call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if code != 200 {
		t.Fatalf("audit: %d", code)
	}
	integ := body["integrity"].(map[string]any)
	if integ["valid"] != true || integ["adapter"] != "local-hash-chain" {
		t.Fatalf("integrity: %v", integ)
	}
	if !strings.Contains(integ["warning"].(string), "simulated") {
		t.Fatalf("missing simulated warning: %v", integ)
	}
	events := body["events"].([]any)
	if len(events) != 5 {
		t.Fatalf("want 5 events, got %d", len(events))
	}
	raw, _ := json.Marshal(events)
	if strings.Contains(string(raw), "notes") || strings.Contains(string(raw), "202303017") {
		t.Fatalf("audit contains identity or notes: %s", raw)
	}
	// Consent commits the exact student-approved encrypted referral.
	consent := events[3].(map[string]any)
	if consent["ciphertext_hash"] == nil {
		t.Fatal("consent is not bound to an encrypted referral")
	}
	// authority cannot read audit
	code, _ = call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "authority"), nil)
	if code != 403 {
		t.Fatalf("authority read audit: %d", code)
	}
}

// Defect 1: a modified stored record must fail the AUDIT API integrity
// check, not just a hash recomputation.
func TestAuditAPICatchesStoredEnvelopeTamper(t *testing.T) {
	srv, dbPath := setup(t)
	createCase(t, srv.URL)
	otok := token(t, srv.URL, "oversight")
	_, body := call(t, "GET", srv.URL+"/api/audit", otok, nil)
	if body["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("clean journal reported invalid")
	}
	srv.Close()
	// Tamper: flip bytes of the stored envelope in the journal on disk.
	b, _ := os.ReadFile(dbPath)
	s := strings.Replace(string(b), "Y2lwaGVydGV4dC1maXh0dXJl", "dGFtcGVyZWQ=", 1)
	if err := os.WriteFile(dbPath, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	srv2 := reopen(t, dbPath)
	defer srv2.Close()
	_, body = call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	integ := body["integrity"].(map[string]any)
	if integ["valid"] != false {
		raw, _ := json.Marshal(integ)
		t.Fatalf("tampered stored envelope still reported valid: %s", raw)
	}
	// the failing entry must be the CASE_CREATED check
	checks := integ["checks"].([]any)
	first := checks[0].(map[string]any)
	if first["event_type"] != "CASE_CREATED" || first["valid"] != false {
		t.Fatalf("wrong check flagged: %v", first)
	}
}

// Defect 2: after a restart the audit chain (and everything else) persists
// and still verifies through the API.
func TestRestartPersistsAuditAndState(t *testing.T) {
	srv, dbPath := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	srv.Close()

	srv2 := reopen(t, dbPath)
	defer srv2.Close()
	otok := token(t, srv2.URL, "oversight")
	_, body := call(t, "GET", srv2.URL+"/api/audit", otok, nil)
	integ := body["integrity"].(map[string]any)
	if integ["valid"] != true {
		raw, _ := json.Marshal(body)
		t.Fatalf("audit invalid after restart: %s", raw)
	}
	if n := len(body["events"].([]any)); n != 5 {
		t.Fatalf("audit reset after restart: %d events", n)
	}
	_, st := call(t, "GET", srv2.URL+"/api/state", token(t, srv2.URL, "student"), nil)
	consent := st["consent"].(map[string]any)
	if st["has_case"] != true || st["has_referral"] != true || consent["granted"] != true {
		t.Fatalf("state lost after restart: %v", st)
	}
	// authority can still read the referral after restart
	code, _ := call(t, "GET", srv2.URL+"/api/referral", token(t, srv2.URL, "authority"), nil)
	if code != 200 {
		t.Fatalf("referral read after restart: %d", code)
	}
}

func TestStateShape(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	code, body := call(t, "GET", srv.URL+"/api/state", token(t, srv.URL, "student"), nil)
	if code != 200 || body["has_case"] != false || body["role"] != "student" {
		t.Fatalf("fresh state: %d %v", code, body)
	}
	createCase(t, srv.URL)
	_, body = call(t, "GET", srv.URL+"/api/state", token(t, srv.URL, "student"), nil)
	consent := body["consent"].(map[string]any)
	if body["has_case"] != true || consent["granted"] != false || consent["case_id"] != testCaseID {
		t.Fatalf("state after case: %v", body)
	}
}

func TestBodyLimit(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	big := strings.Repeat("A", 201*1024)
	code, _ := call(t, "POST", srv.URL+"/api/case", token(t, srv.URL, "counsellor"),
		map[string]any{"student_id": "student", "case_id": testCaseID, "envelope": map[string]any{"algorithm": "AES-256-GCM+RSA-OAEP-SHA256", "iv": "MTIzNDU2Nzg5MDEy", "ciphertext": big, "wrapped_keys": map[string]string{"student": "d3JhcHBlZA==", "counsellor": "d3JhcHBlZA=="}}})
	if code != 400 {
		t.Fatalf("oversize body: %d", code)
	}
}

// --- v0.3 bidirectional audit coverage ---

// rewriteJournal loads the journal as generic JSON, applies fn, and saves.
func rewriteJournal(t *testing.T, dbPath string, fn func(map[string]any)) {
	t.Helper()
	b, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var j map[string]any
	if err := json.Unmarshal(b, &j); err != nil {
		t.Fatal(err)
	}
	fn(j)
	out, _ := json.MarshalIndent(j, "", "  ")
	if err := os.WriteFile(dbPath, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Deleted record with intact events: the CASE_REFERRED event must fail
// because its stored record is gone (no silent skip).
func TestAuditCatchesDeletedRecord(t *testing.T) {
	srv, dbPath := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	srv.Close()
	rewriteJournal(t, dbPath, func(j map[string]any) { j["referral"] = nil })

	srv2 := reopen(t, dbPath)
	defer srv2.Close()
	_, body := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	integ := body["integrity"].(map[string]any)
	if integ["valid"] != false {
		raw, _ := json.Marshal(integ)
		t.Fatalf("deleted referral still reported valid: %s", raw)
	}
	found := false
	for _, c := range integ["checks"].([]any) {
		m := c.(map[string]any)
		if m["event_type"] == "CASE_REFERRED" && m["valid"] == false {
			found = true
		}
	}
	if !found {
		t.Fatalf("no explicit failing check for the orphaned event: %v", integ["checks"])
	}
}

// Truncated chain with intact record: the referral record has no matching
// successful event, an explicit coverage failure.
func TestAuditCatchesTruncatedChain(t *testing.T) {
	srv, dbPath := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	srv.Close()
	rewriteJournal(t, dbPath, func(j map[string]any) {
		events := j["audit_events"].([]any)
		// drop the CASE_REFERRED event (last), keep record; chain links stay valid
		j["audit_events"] = events[:len(events)-1]
	})

	srv2 := reopen(t, dbPath)
	defer srv2.Close()
	_, body := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	integ := body["integrity"].(map[string]any)
	if integ["valid"] != false {
		raw, _ := json.Marshal(integ)
		t.Fatalf("truncated chain with intact referral reported valid: %s", raw)
	}
	found := false
	for _, c := range integ["checks"].([]any) {
		m := c.(map[string]any)
		if strings.HasPrefix(m["seq"].(string), "coverage-ref:") && m["valid"] == false {
			found = true
		}
	}
	if !found {
		t.Fatalf("no explicit coverage failure for the orphaned record: %v", integ["checks"])
	}
}

// Clean full flow must still report valid with the stricter checks.
func TestAuditCoverageCleanFlowValid(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	_, body := call(t, "GET", srv.URL+"/api/audit", token(t, srv.URL, "oversight"), nil)
	if body["integrity"].(map[string]any)["valid"] != true {
		raw, _ := json.Marshal(body["integrity"])
		t.Fatalf("clean flow reported invalid: %s", raw)
	}
}

// --- /api/login (additive, optional persona login) ---

func TestLoginIssuesRoleToken(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/api/login", "application/json",
		bytes.NewReader([]byte(`{"username":"student","password":"demo-student-01"}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	if out["role"] != "student" || out["token"] == "" {
		t.Fatalf("bad login response: %v", out)
	}
	// the token works on the API
	code, _ := call(t, "GET", srv.URL+"/api/state", out["token"].(string), nil)
	if code != 200 {
		t.Fatalf("login token rejected: %d", code)
	}
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	for _, body := range []string{
		`{"username":"student","password":"wrong"}`,
		`{"username":"counsellor","password":"demo-student-01"}`, // cross-persona password
	} {
		resp, _ := http.Post(srv.URL+"/api/login", "application/json", bytes.NewReader([]byte(body)))
		if resp.StatusCode != 401 {
			t.Fatalf("%s -> %d", body, resp.StatusCode)
		}
		resp.Body.Close()
	}
	// malformed
	resp, _ := http.Post(srv.URL+"/api/login", "application/json", bytes.NewReader([]byte(`{"username":"student"}`)))
	if resp.StatusCode != 400 {
		t.Fatalf("missing password: %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestLoginRateLimit(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	var last int
	for i := 0; i < 6; i++ {
		resp, _ := http.Post(srv.URL+"/api/login", "application/json", bytes.NewReader([]byte(`{"username":"student","password":"nope"}`)))
		last = resp.StatusCode
		resp.Body.Close()
	}
	if last != 429 {
		t.Fatalf("6th failure: %d, want 429", last)
	}
}

func demoPassword(role string) string {
	for _, c := range demoCredential {
		if c.role == role {
			return c.password
		}
	}
	return "invalid"
}
