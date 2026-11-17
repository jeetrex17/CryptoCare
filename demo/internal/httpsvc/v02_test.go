package httpsvc

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"cryptocare-demo/internal/store"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAccountKeyBoundaryAndRestart(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "db.json")
	vault := db + ".keys.json"
	st, _ := store.Open(db)
	svc := New(st, "", "127.0.0.1:0")
	if err := svc.ConfigureKeys(vault); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	defer srv.Close()
	original, _ := os.ReadFile(vault)
	info, _ := os.Stat(vault)
	if info.Mode().Perm() != 0600 {
		t.Fatal("vault mode")
	}
	salts := map[string]bool{}
	for role, k := range svc.keys {
		if salts[k.Salt] {
			t.Fatal("shared salt")
		}
		salts[k.Salt] = true
		salt, _ := base64.StdEncoding.DecodeString(k.Salt)
		iv, _ := base64.StdEncoding.DecodeString(k.IV)
		ct, _ := base64.StdEncoding.DecodeString(k.Encrypted)
		dk, _ := pbkdf2.Key(sha256.New, "wrong", salt, k.Iterations, 32)
		block, _ := aes.NewCipher(dk)
		gcm, _ := cipher.NewGCM(block)
		if _, err := gcm.Open(nil, iv, ct, []byte(role)); err == nil {
			t.Fatal("wrong password decrypted")
		}
	}
	for _, role := range []string{"student", "counsellor", "authority", "oversight", "case-admin"} {
		tok := token(t, srv.URL, role)
		code, b := call(t, "GET", srv.URL+"/api/keys/me", tok, nil)
		if role == "oversight" || role == "case-admin" {
			if code != 403 {
				t.Fatalf("%s has key", role)
			}
		} else if code != 200 || b["role"] != role {
			t.Fatal("own key")
		}
		other := "student"
		if role == other {
			other = "authority"
		}
		code, _ = call(t, "GET", srv.URL+"/api/keys/me?role="+other, tok, nil)
		if code != 403 {
			t.Fatal("cross key")
		}
		code, _ = call(t, "POST", srv.URL+"/api/keys/public", tok, map[string]any{"role": "oversight"})
		if code != 405 {
			t.Fatal("directory writable")
		}
		call(t, "POST", srv.URL+"/api/logout", tok, nil)
		for _, p := range []string{"state", "case", "consent", "referral", "notes", "audit", "storage", "session", "keys/me", "keys/public", "logout", "students", "referral-preview", "authority-requests", "consent-request", "authority-students"} {
			code, _ = call(t, "GET", srv.URL+"/api/"+p, tok, nil)
			if code != 401 {
				t.Fatalf("replay %s: %d", p, code)
			}
		}
	}
	// Fifth bad attempt is generic 401; the sixth is throttled, other account stays usable.
	for i := 0; i < 6; i++ {
		code, _ := call(t, "POST", srv.URL+"/api/login", "", map[string]any{"username": "student", "password": "wrong"})
		want := 401
		if i == 5 {
			want = 429
		}
		if code != want {
			t.Fatalf("throttle %d: %d", i, code)
		}
	}
	token(t, srv.URL, "authority")
	// Roles are derived from credentials, not a client role field.
	code, b := call(t, "POST", srv.URL+"/api/login", "", map[string]any{"username": "authority", "password": "demo-authority-01", "role": "student"})
	if code != 200 || b["role"] != "authority" {
		t.Fatal("role override")
	}
	old := b["token"].(string)
	st2, _ := store.Open(db)
	svc2 := New(st2, "", "127.0.0.1:0")
	if err := svc2.ConfigureKeys(vault); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(vault)
	if !bytes.Equal(original, after) {
		t.Fatal("vault overwritten")
	}
	srv2 := httptest.NewServer(svc2.Handler())
	defer srv2.Close()
	code, _ = call(t, "GET", srv2.URL+"/api/state", old, nil)
	if code != 401 {
		t.Fatal("session survived restart")
	}
	otherStore, _ := store.Open(filepath.Join(dir, "other.json"))
	if err := New(otherStore, "", "127.0.0.1:0").ConfigureKeys(vault); err == nil {
		t.Fatal("generation mismatch accepted")
	}
	var v keyVault
	json.Unmarshal(original, &v)
	v.Keys["student"] = v.Keys["authority"]
	bad, _ := json.Marshal(v)
	os.WriteFile(vault, bad, 0600)
	if err := New(st2, "", "127.0.0.1:0").ConfigureKeys(vault); err == nil {
		t.Fatal("key replacement accepted")
	}
	os.WriteFile(vault, original, 0600)
	os.Remove(vault)
	if err := New(st2, "", "127.0.0.1:0").ConfigureKeys(vault); err == nil {
		t.Fatal("missing vault replaced")
	}
	web := filepath.Join(dir, "web")
	os.Mkdir(web, 0700)
	fresh, _ := store.Open(filepath.Join(dir, "fresh.json"))
	if err := New(fresh, web, "127.0.0.1:0").ConfigureKeys(filepath.Join(web, "keys.json")); err == nil {
		t.Fatal("vault inside web")
	}
}
