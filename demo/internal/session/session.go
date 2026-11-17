// Package session is the demo-session harness of contract v0.1: POST
// /api/demo-session issues a bearer token for a role. There is no
// password; the role picker intentionally switches demo personas, not
// college authentication. Tokens are in-memory, random 128-bit, no expiry.
package session

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"sync"
)

// Notice is returned with every issued token.
const Notice = "demo harness: role picker session, not college authentication; synthetic data only"

// ValidRoles are the contract v0.1 roles.
var ValidRoles = []string{"student", "counsellor", "authority", "oversight", "case-admin"}

func ValidRole(role string) bool {
	for _, r := range ValidRoles {
		if r == role {
			return true
		}
	}
	return false
}

// Manager issues and verifies bearer tokens.
type Manager struct {
	mu      sync.Mutex
	byToken map[string]string // token -> role
}

func NewManager() *Manager { return &Manager{byToken: map[string]string{}} }

// Issue creates a token for a valid role.
func (m *Manager) Issue(role string) (string, error) {
	if !ValidRole(role) {
		return "", fmt.Errorf("unknown role %q", role)
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	m.mu.Lock()
	m.byToken[tok] = role
	m.mu.Unlock()
	return tok, nil
}

// Role resolves a bearer token.
func (m *Manager) Role(token string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.byToken[token]
	return r, ok
}
