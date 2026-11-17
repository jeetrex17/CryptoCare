package httpsvc

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"testing"
)

func TestMalformedEnvelopeAndAmbiguousJSON(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	tok := token(t, srv.URL, "counsellor")
	for _, field := range []string{"iv", "ciphertext", "wrapped_keys"} {
		env := makeEnvelope("student", "counsellor")
		switch field {
		case "iv":
			env[field] = "eA=="
		case "ciphertext":
			env[field] = "eA=="
		case "wrapped_keys":
			env[field] = map[string]string{"student": "eA==", "counsellor": "eA=="}
		}
		code, _ := call(t, "POST", srv.URL+"/api/case", tok, map[string]any{"case_id": testCaseID, "student_id": "student", "envelope": env})
		if code != 400 {
			t.Fatalf("malformed %s: %d", field, code)
		}
	}
	for _, body := range []string{`{"username":"student","username":"authority","password":"demo-authority-01"}`, `{"username":"authority","password":"demo-authority-01"} {}`, `{"username":"authority","password":"demo-authority-01","nested":{"x":1,"x":2}}`} {
		r, _ := http.NewRequest("POST", srv.URL+"/api/login", bytes.NewBufferString(body))
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatal("ambiguous JSON accepted")
		}
	}
}
func TestLocalOriginAndSecurityHeaders(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	for _, test := range []struct {
		host, origin string
		want         int
	}{{"evil.example", "", 403}, {"", "https://evil.example", 403}, {"", "", 200}} {
		r, _ := http.NewRequest("GET", srv.URL+"/api/public/chain", nil)
		if test.host != "" {
			r.Host = test.host
		}
		if test.origin != "" {
			r.Header.Set("Origin", test.origin)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != test.want {
			t.Fatalf("host/origin: %d", resp.StatusCode)
		}
		for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
			if resp.Header.Get(h) == "" {
				t.Fatalf("missing %s", h)
			}
		}
	}
}
func TestConsentCannotBeReplacedAfterRelease(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	createReferral(t, srv.URL)
	code, _ := call(t, "POST", srv.URL+"/api/consent", token(t, srv.URL, "student"), map[string]any{"case_id": testCaseID, "granted": true, "envelope": makeEnvelope("authority", "counsellor")})
	if code != 409 {
		t.Fatal("released consent rewritten")
	}
}
func TestApprovedReferralTamperingIsDetected(t *testing.T) {
	srv, db := setup(t)
	createCase(t, srv.URL)
	grantConsent(t, srv.URL)
	srv.Close()
	rewriteJournal(t, db, func(j map[string]any) {
		var altered any
		b, _ := json.Marshal(makeEnvelope("authority", "counsellor"))
		json.Unmarshal(b, &altered)
		m := altered.(map[string]any)
		m["ciphertext"] = "YWx0ZXJlZC1jaXBoZXJ0ZXh0"
		b, _ = json.Marshal(m)
		j["approved_referrals"].(map[string]any)[testCaseID] = string(b)
	})
	srv2 := reopen(t, db)
	defer srv2.Close()
	_, b := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
	if b["integrity"].(map[string]any)["valid"] != false {
		t.Fatal("approved envelope tampering undetected")
	}
	// The owning counsellor must receive the same failing coverage result.
	_, b = call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "counsellor"), nil)
	if b["integrity"].(map[string]any)["valid"] != false {
		t.Fatal("counsellor coverage failure hidden")
	}
}

func TestConsentFlagMustMatchLatestEvent(t *testing.T) {
	for _, scenario := range []string{"grant-flipped-off", "revocation-restored"} {
		t.Run(scenario, func(t *testing.T) {
			srv, db := setup(t)
			createCase(t, srv.URL)
			grantConsent(t, srv.URL)
			_, before := call(t, "GET", srv.URL+"/api/state", token(t, srv.URL, "student"), nil)
			if before["consent"].(map[string]any)["granted"] != true {
				t.Fatal("setup")
			}
			var old map[string]any
			raw, _ := os.ReadFile(db)
			json.Unmarshal(raw, &old)
			if scenario == "revocation-restored" {
				code, _ := call(t, "POST", srv.URL+"/api/consent", token(t, srv.URL, "student"), map[string]any{"case_id": testCaseID, "proposal_id": "proposal_" + testCaseID[5:], "granted": false})
				if code != 200 {
					t.Fatal("revoke")
				}
			}
			srv.Close()
			rewriteJournal(t, db, func(j map[string]any) {
				if scenario == "grant-flipped-off" {
					j["consent"].(map[string]any)[testCaseID] = false
				} else {
					j["consent"].(map[string]any)[testCaseID] = true
					j["approved_referrals"] = old["approved_referrals"]
				}
			})
			srv2 := reopen(t, db)
			defer srv2.Close()
			_, b := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
			if b["integrity"].(map[string]any)["valid"] != false {
				t.Fatalf("consent history mismatch accepted: %s", scenario)
			}
		})
	}
}

func TestAuditRejectsRecordIdentifierTransplant(t *testing.T) {
	for _, kind := range []string{"case", "note"} {
		t.Run(kind, func(t *testing.T) {
			srv, db := setup(t)
			createCase(t, srv.URL)
			addNote(t, srv.URL)
			srv.Close()
			rewriteJournal(t, db, func(j map[string]any) {
				if kind == "case" {
					j["case"].(map[string]any)["case_id"] = "case_ffffffffffffffffffffffffffffffff"
				} else {
					j["notes"].([]any)[0].(map[string]any)["case_id"] = "case_ffffffffffffffffffffffffffffffff"
				}
			})
			srv2 := reopen(t, db)
			defer srv2.Close()
			_, b := call(t, "GET", srv2.URL+"/api/audit", token(t, srv2.URL, "oversight"), nil)
			if b["integrity"].(map[string]any)["valid"] != false {
				t.Fatal("record ID transplant accepted")
			}
		})
	}
}

func TestConsentRequiresExplicitBooleanAndScopedPreview(t *testing.T) {
	srv, _ := setup(t)
	defer srv.Close()
	createCase(t, srv.URL)
	for _, body := range []map[string]any{{"case_id": testCaseID}, {"case_id": testCaseID, "granted": nil}} {
		code, _ := call(t, "POST", srv.URL+"/api/consent", token(t, srv.URL, "student"), body)
		if code != 400 {
			t.Fatal("implicit revoke accepted")
		}
	}
	grantConsent(t, srv.URL)
	for _, id := range []string{"counsellor", "counsellor-2", "student", "authority", "case-admin", "oversight"} {
		tok := tokenWithPassword(t, srv.URL, id)
		code, _ := call(t, "GET", srv.URL+"/api/referral-preview?case_id="+testCaseID, tok, nil)
		want := 403
		if id == "counsellor" {
			want = 200
		}
		if id == "counsellor-2" {
			want = 404
		}
		if code != want {
			t.Fatalf("preview %s: %d", id, code)
		}
	}
}
