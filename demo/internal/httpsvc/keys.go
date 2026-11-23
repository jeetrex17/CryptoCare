package httpsvc

// Synthetic key provisioning only. Published demo passwords are not secrets.
// Each authenticated account gets only its own password-encrypted private key.
// The provisioning server knows these passwords: this is NOT zero knowledge.
import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const keyIterations = 210000

type keyFixture struct {
	Public     string `json:"public_key"`
	Salt       string `json:"salt"`
	IV         string `json:"iv"`
	Encrypted  string `json:"encrypted_private_key"`
	Iterations int    `json:"iterations"`
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// ConfigureKeys must run before serving. The vault accompanies this database.
type keyVault struct {
	Generation string                `json:"generation"`
	Keys       map[string]keyFixture `json:"keys"`
}

func (s *Service) ConfigureKeys(path string) error {
	generation, binding, hasRecords := s.st.KeyVaultState()
	cs, _, _, _ := s.st.AllSnapshot()
	for _, c := range cs {
		if assignedTo(c.StudentID) != c.CounsellorID || c.CounsellorID == "" || validateEnvelope([]byte(c.EnvelopeJSON), c.StudentID, c.CounsellorID) != nil {
			return fmt.Errorf("legacy or invalid case ownership; restore a v0.3 journal or use --fresh")
		}
	}
	if generation == "" {
		return fmt.Errorf("legacy journal has no key generation; use --fresh")
	}
	if s.webDir != "" {
		vaultAbs, _ := filepath.Abs(path)
		webAbs, _ := filepath.Abs(s.webDir)
		rel, err := filepath.Rel(webAbs, vaultAbs)
		if err != nil || rel == "." || (!strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && rel != "..") {
			return fmt.Errorf("key vault must be outside web directory")
		}
	}
	bind := func(keys map[string]keyFixture) error {
		pubs := map[string]string{}
		for role, k := range keys {
			pubs[role] = k.Public
		}
		raw, _ := json.Marshal(pubs)
		sum := sha256.Sum256(raw)
		return s.st.BindKeyVault(hex.EncodeToString(sum[:]))
	}

	raw, err := os.ReadFile(path)
	if err == nil {
		var vault keyVault
		if info, e := os.Stat(path); e != nil || info.Mode().Perm() != 0600 {
			return fmt.Errorf("key vault must have mode 0600")
		}
		if err = json.Unmarshal(raw, &vault); err != nil {
			return err
		}
		if vault.Generation != generation {
			return fmt.Errorf("key vault generation mismatch; restore paired files or use --fresh")
		}
		s.keys = vault.Keys
		for _, cred := range demoCredential {
			if cred.role == "oversight" || cred.role == "case-admin" {
				continue
			}
			role := cred.username
			k, ok := s.keys[role]
			if !ok || k.Public == "" || k.Encrypted == "" || k.Iterations != keyIterations {
				return fmt.Errorf("invalid synthetic key vault")
			}
		}
		return bind(s.keys)
	}
	if !os.IsNotExist(err) {
		return err
	}
	if binding != "" || hasRecords {
		return fmt.Errorf("key vault missing for existing journal; restore paired files or use --fresh")
	}
	keys := map[string]keyFixture{}
	for _, cred := range demoCredential {
		if cred.role == "oversight" || cred.role == "case-admin" {
			continue
		}
		priv, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return err
		}
		pub, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
		if err != nil {
			return err
		}
		pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
		if err != nil {
			return err
		}
		salt := make([]byte, 16)
		iv := make([]byte, 12)
		if _, err = rand.Read(salt); err != nil {
			return err
		}
		if _, err = rand.Read(iv); err != nil {
			return err
		}
		dk, err := pbkdf2.Key(sha256.New, cred.password, salt, keyIterations, 32)
		if err != nil {
			return err
		}
		block, err := aes.NewCipher(dk)
		if err != nil {
			return err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return err
		}
		encrypted := gcm.Seal(nil, iv, pkcs8, []byte(cred.username))
		clear(pkcs8)
		clear(dk)
		keys[cred.username] = keyFixture{b64(pub), b64(salt), b64(iv), b64(encrypted), keyIterations}
	}
	raw, err = json.Marshal(keyVault{generation, keys})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	s.keys = keys
	return bind(keys)
}
func (s *Service) publicKeys(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != "GET" {
		writeErr(w, 405, "GET only")
		return
	}
	if s.keys == nil {
		writeErr(w, 503, "synthetic keys not configured")
		return
	}
	out := map[string]string{}
	for id, k := range s.keys {
		if id == accountID(r) || role == "counsellor" && (assignedTo(id) == accountID(r) || id == "authority") || role == "student" && (id == assignedTo(accountID(r)) || id == "authority") {
			out[id] = k.Public
		}
	}
	writeJSON(w, 200, map[string]any{"public_keys": out})
}
func (s *Service) ownKey(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != "GET" {
		writeErr(w, 405, "GET only")
		return
	}
	if wanted := r.URL.Query().Get("role"); wanted != "" && wanted != accountID(r) {
		writeErr(w, 403, "another account's key is unavailable")
		return
	}
	if role == "oversight" || role == "case-admin" {
		writeErr(w, 403, "this account has no content decryption key")
		return
	}
	k, ok := s.keys[accountID(r)]
	if !ok {
		writeErr(w, 503, "synthetic keys not configured")
		return
	}
	writeJSON(w, 200, map[string]any{"role": role, "account_id": accountID(r), "key": k})
}
func (s *Service) sessionInfo(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != "GET" {
		writeErr(w, 405, "GET only")
		return
	}
	writeJSON(w, 200, map[string]any{"role": role, "account_id": accountID(r), "profile": accountProfile(accountID(r), role)})
}
func (s *Service) logout(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != "POST" {
		writeErr(w, 405, "POST only")
		return
	}
	s.sessions.Revoke(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	writeJSON(w, 200, map[string]bool{"logged_out": true})
}
