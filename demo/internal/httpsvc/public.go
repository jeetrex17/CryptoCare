package httpsvc

import (
	"net"

	"cryptocare-demo/internal/audit"
	"net/http"
)

// publicWarning is the exact limitation text of contract v0.1.2.
const publicWarning = "Local simulation, not Fabric or external anchoring. An administrator can rewrite both records and audit history."

// publicEvent is the redacted public view of one audit event: chain
// metadata only. No case/note IDs, actor roles, ciphertext hashes, or
// envelope material (explicit DTO, not blacklist filtering).
type publicEvent struct {
	Seq          int    `json:"seq"`
	EventType    string `json:"event_type"`
	Timestamp    string `json:"timestamp"`
	PreviousHash string `json:"previous_hash"`
	EventHash    string `json:"event_hash"`
	Adapter      string `json:"adapter"`
}

// publicCheck is the identifier-free public view of one integrity check.
// Coverage failures map to a generic category with no sequence or ID.
type publicCheck struct {
	Seq       *int   `json:"seq,omitempty"`
	EventType string `json:"event_type"`
	Valid     bool   `json:"valid"`
}

// isLoopbackBind reports whether a listen address binds loopback only.
func isLoopbackBind(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// publicChain implements GET /api/public/chain: unauthenticated, read-only
// verification of the local hash chain against the current store. The
// route is only registered when the server binds a loopback address.
func (s *Service) publicChain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, 405, "GET only")
		return
	}
	if s.st.FabricEnabled() {
		s.fabricPublic(w, r)
		return
	}
	events, checks, valid := s.integrity()
	pubEvents := []publicEvent{}
	pubChecks := []publicCheck{}
	for i, e := range events {
		pubEvents = append(pubEvents, publicEvent{Seq: i + 1, EventType: e.EventType, Timestamp: e.Timestamp, PreviousHash: e.PreviousHash, EventHash: e.EventHash, Adapter: audit.AdapterName})
	}
	for i, c := range checks {
		if i < len(events) {
			seq := i + 1
			pubChecks = append(pubChecks, publicCheck{Seq: &seq, EventType: c.EventType, Valid: c.Valid})
		} else {
			pubChecks = append(pubChecks, publicCheck{EventType: "COVERAGE_CHECK", Valid: c.Valid})
		}
	}
	writeJSON(w, 200, map[string]any{
		"events": pubEvents,
		"integrity": map[string]any{
			"valid":   valid,
			"checks":  pubChecks,
			"adapter": audit.AdapterName,
			"warning": publicWarning,
		},
	})
}
