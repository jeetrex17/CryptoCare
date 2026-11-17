// Package session provides expiring, revocable synthetic-account sessions.
package session

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"sync"
	"time"
)

const Notice = "synthetic demo accounts, not college authentication; synthetic data only"

var ValidRoles = []string{"student", "counsellor", "authority", "oversight", "case-admin"}

func ValidRole(role string) bool {
	for _, r := range ValidRoles {
		if r == role {
			return true
		}
	}
	return false
}

type entry struct {
	role     string
	account  string
	expires  time.Time
	lastUsed time.Time
}
type Manager struct {
	mu      sync.Mutex
	byToken map[string]entry
}

func NewManager() *Manager                           { return &Manager{byToken: map[string]entry{}} }
func (m *Manager) Issue(role string) (string, error) { return m.IssueAccount(role, role) }
func (m *Manager) IssueAccount(account, role string) (string, error) {
	if !ValidRole(role) {
		return "", fmt.Errorf("unknown role %q", role)
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	m.mu.Lock()
	defer m.mu.Unlock()
	for token, e := range m.byToken {
		if time.Now().After(e.expires) {
			delete(m.byToken, token)
		}
	}
	m.byToken[tok] = entry{role: role, account: account, expires: time.Now().Add(8 * time.Hour), lastUsed: time.Now()}
	return tok, nil
}
func (m *Manager) Role(token string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.byToken[token]
	if !ok {
		return "", false
	}
	if time.Now().After(e.expires) || time.Since(e.lastUsed) > 60*time.Minute {
		delete(m.byToken, token)
		return "", false
	}
	e.lastUsed = time.Now()
	m.byToken[token] = e
	return e.role, true
}
func (m *Manager) Revoke(token string) { m.mu.Lock(); defer m.mu.Unlock(); delete(m.byToken, token) }

func (m *Manager) Account(token string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.byToken[token]
	if !ok || time.Now().After(e.expires) || time.Since(e.lastUsed) > 60*time.Minute {
		return "", false
	}
	return e.account, true
}
