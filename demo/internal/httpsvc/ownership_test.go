package httpsvc

import (
	"cryptocare-demo/internal/store"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccountOwnershipAcrossAllCaseRoutes(t *testing.T) {
	srv, db := setup(t)
	defer srv.Close()
	tokens := map[string]string{}
	for _, id := range []string{"student", "student-2", "student-3", "counsellor", "counsellor-2", "authority", "case-admin", "oversight"} {
		tokens[id] = tokenWithPassword(t, srv.URL, id)
	}
	ids := []string{"case_00000000000000000000000000000001", "case_00000000000000000000000000000002", "case_00000000000000000000000000000003"}
	owners := []string{"student", "student-2", "student-3"}
	counsellors := []string{"counsellor", "counsellor", "counsellor-2"}
	for i, owner := range owners {
		code, b := call(t, "POST", srv.URL+"/api/case", tokens[counsellors[i]], map[string]any{"case_id": ids[i], "student_id": owner, "envelope": makeEnvelope(owner, counsellors[i])})
		if code != 201 {
			t.Fatalf("create %s: %d %v", owner, code, b)
		}
	}
	for i, owner := range owners {
		id := ids[i]
		counsellor := counsellors[i]
		for _, viewer := range owners {
			code, _ := call(t, "GET", srv.URL+"/api/case?case_id="+id, tokens[viewer], nil)
			want := 404
			if viewer == owner {
				want = 200
			}
			if code != want {
				t.Fatalf("%s reading %s: %d", viewer, owner, code)
			}
		}
		for _, viewer := range []string{"counsellor", "counsellor-2"} {
			code, _ := call(t, "GET", srv.URL+"/api/case?case_id="+id, tokens[viewer], nil)
			want := 404
			if viewer == counsellor {
				want = 200
			}
			if code != want {
				t.Fatalf("%s reading %s: %d", viewer, owner, code)
			}
		}
		for _, viewer := range []string{"student", "student-2", "student-3"} {
			if viewer == owner {
				continue
			}
			for _, path := range []string{"consent", "notes?case_id=" + id} {
				method := "POST"
				payload := any(map[string]any{"case_id": id, "granted": true, "envelope": makeEnvelope("authority", counsellor)})
				if strings.HasPrefix(path, "notes") {
					method = "GET"
					payload = nil
				}
				code, _ := call(t, method, srv.URL+"/api/"+path, tokens[viewer], payload)
				if code != 404 {
					t.Fatalf("cross student %s %s: %d", viewer, path, code)
				}
			}
		}
		other := "counsellor"
		if counsellor == other {
			other = "counsellor-2"
		}
		for _, route := range []string{"notes", "referral"} {
			payload := map[string]any{"case_id": id, "note_id": "note_00000000000000000000000000000001", "envelope": makeEnvelope(owner, counsellor)}
			code, _ := call(t, "POST", srv.URL+"/api/"+route, tokens[other], payload)
			if code != 404 {
				t.Fatalf("cross counsellor %s: %d", route, code)
			}
		}
		code, _ := call(t, "GET", srv.URL+"/api/referral?case_id="+id, tokens["authority"], nil)
		if code != 404 {
			t.Fatal("unreleased referral visible")
		}
		requestConsent(t, srv.URL, id, owner, counsellor)
		approved := makeEnvelope("authority", counsellor)
		code, b := call(t, "POST", srv.URL+"/api/consent", tokens[owner], map[string]any{"case_id": id, "proposal_id": "proposal_" + id[5:], "granted": true, "envelope": approved})
		if code != 200 {
			t.Fatalf("approve: %d %v", code, b)
		}
		altered := makeEnvelope("authority", counsellor)
		altered["ciphertext"] = "YWx0ZXJlZC1jaXBoZXJ0ZXh0"
		code, _ = call(t, "POST", srv.URL+"/api/referral", tokens[counsellor], map[string]any{"case_id": id, "envelope": altered})
		if code != 409 {
			t.Fatalf("changed approved payload accepted: %d", code)
		}
		code, _ = call(t, "POST", srv.URL+"/api/referral", tokens[counsellor], map[string]any{"case_id": id, "envelope": approved})
		if code != 201 {
			t.Fatalf("release: %d", code)
		}
		code, b = call(t, "GET", srv.URL+"/api/referral?case_id="+id, tokens["authority"], nil)
		if code != 200 {
			t.Fatal("authority cannot read released referral")
		}
		raw, _ := json.Marshal(b)
		for _, forbidden := range []string{"student_id", "counsellor_id", "student-3", "STU-", "Maya"} {
			if strings.Contains(string(raw), forbidden) {
				t.Fatalf("authority metadata leak: %s", raw)
			}
		}
	}
	for _, id := range []string{"counsellor", "counsellor-2"} {
		_, b := call(t, "GET", srv.URL+"/api/audit", tokens[id], nil)
		for _, v := range b["events"].([]any) {
			e := v.(map[string]any)
			for i, cid := range ids {
				if e["case_id"] == cid && counsellors[i] != id {
					t.Fatal("cross counsellor audit leak")
				}
			}
		}
	}
	// Two cases for one counsellor require selection; guessing a case ID never broadens visibility.
	code, _ := call(t, "GET", srv.URL+"/api/case", tokens["counsellor"], nil)
	if code != 404 {
		t.Fatal("ambiguous selection")
	}
	// Restart preserves all three ownership records, consent bindings, and valid audit coverage.
	srv2 := reopen(t, db)
	defer srv2.Close()
	for i, owner := range owners {
		tok := tokenWithPassword(t, srv2.URL, owner)
		code, _ := call(t, "GET", srv2.URL+"/api/case?case_id="+ids[i], tok, nil)
		if code != 200 {
			t.Fatal("ownership lost on restart")
		}
	}
	_, b := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != true {
		t.Fatal("multi case audit failed")
	}
}

func tokenWithPassword(t *testing.T, base, id string) string {
	t.Helper()
	password := ""
	for _, c := range demoCredential {
		if c.username == id {
			password = c.password
		}
	}
	code, b := call(t, "POST", base+"/api/login", "", map[string]any{"username": id, "password": password})
	if code != 200 {
		t.Fatalf("login %s: %d", id, code)
	}
	if b["account_id"] != id {
		t.Fatal("account identity missing")
	}
	return b["token"].(string)
}

func TestEligibleStudentAndPerAccountKeys(t *testing.T) {
	st, _ := store.Open(t.TempDir() + "/db.json")
	svc := New(st, "", "127.0.0.1:0")
	if err := svc.ConfigureKeys(t.TempDir() + "/keys.json"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	defer srv.Close()
	for _, id := range []string{"student", "student-2", "student-3", "counsellor", "counsellor-2", "authority", "case-admin", "oversight"} {
		tok := tokenWithPassword(t, srv.URL, id)
		_, b := call(t, "GET", srv.URL+"/api/keys/public", tok, nil)
		pubs := b["public_keys"].(map[string]any)
		if id == "authority" && len(pubs) != 1 {
			t.Fatal("Authority received a student public-key directory")
		}
		for key := range pubs {
			if key != id && !(assignedTo(key) == id) && key != assignedTo(id) && key != "authority" {
				t.Fatalf("unrelated key directory entry %s -> %s", id, key)
			}
		}
		for _, other := range []string{"student", "student-2", "student-3", "counsellor", "counsellor-2", "authority"} {
			code, _ := call(t, "GET", srv.URL+"/api/keys/me?role="+other, tok, nil)
			want := 403
			if id == other {
				want = 200
			}
			if code != want {
				t.Fatalf("private key %s -> %s: %d", id, other, code)
			}
		}
	}
	tok := token(t, srv.URL, "counsellor")
	code, b := call(t, "GET", srv.URL+"/api/students", tok, nil)
	if code != 200 || len(b["students"].([]any)) != 2 {
		t.Fatal("assigned roster")
	}
	for _, student := range []string{"", "unknown", "student-3"} {
		code, _ := call(t, "POST", srv.URL+"/api/case", tok, map[string]any{"case_id": testCaseID, "student_id": student, "envelope": makeEnvelope("student", "counsellor")})
		if code != 403 {
			t.Fatalf("ineligible student %s: %d", student, code)
		}
	}
	createCase(t, srv.URL)
	_, b = call(t, "GET", srv.URL+"/api/students", tok, nil)
	if len(b["students"].([]any)) != 1 {
		t.Fatal("duplicate student still eligible")
	}
	code, _ = call(t, "POST", srv.URL+"/api/case", tok, map[string]any{"case_id": "case_ffffffffffffffffffffffffffffffff", "student_id": "student", "envelope": makeEnvelope("student", "counsellor")})
	if code != 409 {
		t.Fatal("duplicate case for student")
	}
	code, _ = call(t, "POST", srv.URL+"/api/case", tok, map[string]any{"case_id": "case_ffffffffffffffffffffffffffffffff", "student_id": "student-2", "envelope": makeEnvelope("student", "counsellor")})
	if code != 400 {
		t.Fatal("wrong student encryption recipient accepted")
	}
	for _, role := range []string{"student", "authority", "case-admin", "oversight"} {
		code, _ := call(t, "GET", srv.URL+"/api/students", token(t, srv.URL, role), nil)
		if code != 403 {
			t.Fatal("roster leaked")
		}
	}
}

func TestStartupRejectsOwnerRebinding(t *testing.T) {
	dir := t.TempDir()
	db := dir + "/db.json"
	vault := db + ".keys.json"
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, "", "127.0.0.1:0")
	if err = svc.ConfigureKeys(vault); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	createCase(t, srv.URL)
	srv.Close()
	rewriteJournal(t, db, func(j map[string]any) { j["case"].(map[string]any)["student_id"] = "student-2" })
	st, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err = New(st, "", "127.0.0.1:0").ConfigureKeys(vault); err == nil {
		t.Fatal("ownership changed without re-encryption")
	}
}
