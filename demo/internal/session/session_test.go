package session

import (
	"testing"
	"time"
)

func TestExpiryAndRevocation(t *testing.T) {
	m := NewManager()
	tok, _ := m.Issue("student")
	if r, ok := m.Role(tok); !ok || r != "student" {
		t.Fatal("issue")
	}
	m.Revoke(tok)
	if _, ok := m.Role(tok); ok {
		t.Fatal("replay")
	}
	tok, _ = m.Issue("authority")
	e := m.byToken[tok]
	e.lastUsed = time.Now().Add(-61 * time.Minute)
	m.byToken[tok] = e
	if _, ok := m.Role(tok); ok {
		t.Fatal("idle")
	}
	tok, _ = m.Issue("counsellor")
	e = m.byToken[tok]
	e.expires = time.Now().Add(-time.Second)
	m.byToken[tok] = e
	if _, ok := m.Role(tok); ok {
		t.Fatal("absolute")
	}
}
