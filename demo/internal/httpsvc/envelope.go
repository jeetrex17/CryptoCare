package httpsvc

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
)

// envelopeAlgorithm is the only accepted algorithm label (contract v0.1).
const envelopeAlgorithm = "AES-256-GCM+RSA-OAEP-SHA256"

// envelope mirrors the contract envelope shape. The raw JSON bytes are
// kept for the audit ciphertext hash.
type envelope struct {
	Algorithm   string            `json:"algorithm"`
	IV          string            `json:"iv"`
	Ciphertext  string            `json:"ciphertext"`
	WrappedKeys map[string]string `json:"wrapped_keys"`
}

// validateEnvelope parses raw envelope JSON and enforces the contract
// rules: exact algorithm label, 12-byte IV, non-empty ciphertext, and an
// exact wrapped-recipient set.
func validateEnvelope(raw []byte, recipients ...string) error {
	if err := unambiguousJSON(raw); err != nil {
		return err
	}
	var e envelope
	dec := json.NewDecoder(bytesReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return fmt.Errorf("malformed envelope JSON")
	}
	if e.Algorithm != envelopeAlgorithm {
		return fmt.Errorf("unsupported algorithm %q", e.Algorithm)
	}
	iv, err := base64.StdEncoding.DecodeString(e.IV)
	if err != nil || len(iv) != 12 {
		return fmt.Errorf("iv must be 12 random bytes, standard padded base64")
	}
	ct, err := base64.StdEncoding.DecodeString(e.Ciphertext)
	if err != nil || len(ct) < 16 {
		return fmt.Errorf("ciphertext must include a 16-byte GCM tag, standard padded base64")
	}
	if len(e.WrappedKeys) != len(recipients) {
		return fmt.Errorf("wrapped_keys must be exactly %v", recipients)
	}
	want := append([]string(nil), recipients...)
	sort.Strings(want)
	got := make([]string, 0, len(e.WrappedKeys))
	for k, v := range e.WrappedKeys {
		got = append(got, k)
		if b, err := base64.StdEncoding.DecodeString(v); err != nil || len(b) != 256 {
			return fmt.Errorf("wrapped key for %q must be a 256-byte RSA-2048 ciphertext, standard padded base64", k)
		}
	}
	sort.Strings(got)
	for i := range want {
		if want[i] != got[i] {
			return fmt.Errorf("wrapped_keys must be exactly %v", recipients)
		}
	}
	return nil
}
