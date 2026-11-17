package httpsvc

import (
	"crypto/subtle"
	"net"
	"net/http"
	"sync"
	"time"
)

// demoCredential maps each synthetic account to its role. Account identity
// remains distinct from role; every password is a published demo fixture.
// These are NOT secrets and NOT college authentication: they exist so the
// demo can exercise several accounts sharing a role (DEMO-CREDENTIALS.md).
var demoCredential = []struct {
	username string
	password string
	role     string
}{
	{"student", "demo-student-01", "student"},
	{"student-2", "demo-student-02", "student"},
	{"student-3", "demo-student-03", "student"},
	{"counsellor", "demo-counsellor-01", "counsellor"},
	{"counsellor-2", "demo-counsellor-02", "counsellor"},
	{"authority", "demo-authority-01", "authority"},
	{"oversight", "demo-oversight-01", "oversight"},
	{"case-admin", "demo-admin-01", "case-admin"},
}

// loginNotice is returned with every persona login token.
const loginNotice = "separate synthetic account login, not college authentication; synthetic data only"

// loginTable tracks login failures per client for a simple rate limit:
// 5 failures per minute per account and source IP -> 429.
type loginTable struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLoginTable() *loginTable { return &loginTable{failures: map[string][]time.Time{}} }

func (l *loginTable) limited(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-time.Minute)
	keep := l.failures[ip][:0]
	for _, t := range l.failures[ip] {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	l.failures[ip] = keep
	return len(keep) >= 5
}

func (l *loginTable) failed(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[ip] = append(l.failures[ip], time.Now())
}

func (l *loginTable) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}

// login implements POST /api/login {username, password} -> {token, role,
// notice}. Constant-time comparison; 401 on mismatch; 429 past the
// failure limit.
func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "POST only")
		return
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	b, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, b, &req) {
		return
	}
	if req.Username == "" || req.Password == "" {
		writeErr(w, 400, "username and password required")
		return
	}
	bucket := ip + "\x00" + req.Username
	if s.logins.limited(bucket) {
		writeErr(w, 429, "too many failed logins; wait a minute")
		return
	}
	role := ""
	for _, cred := range demoCredential {
		userMatch := subtle.ConstantTimeCompare([]byte(req.Username), []byte(cred.username)) == 1
		passMatch := subtle.ConstantTimeCompare([]byte(req.Password), []byte(cred.password)) == 1
		if userMatch && passMatch {
			role = cred.role
		}
	}
	if role == "" {
		s.logins.failed(bucket)
		writeErr(w, 401, "invalid demo credentials")
		return
	}
	s.logins.reset(bucket)
	tok, err := s.sessions.IssueAccount(req.Username, role)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"token": tok, "role": role, "account_id": req.Username, "notice": loginNotice, "profile": accountProfile(req.Username, role)})
}
