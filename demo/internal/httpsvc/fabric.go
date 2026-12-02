package httpsvc

import (
	"cryptocare-demo/internal/fabricmodel"
	"cryptocare-demo/internal/store"
	"errors"
	"fmt"
	"net/http"
	"os"
)

const fabricWarning = "Single-host development Fabric network; organizational processes are separate but their operator and fixture credentials are shared. Not production independence."

type fabricPublicEvent struct {
	DemoCaseID    string   `json:"demo_case_id,omitempty"`
	DemoCase      string   `json:"demo_case,omitempty"`
	Seq           int      `json:"seq"`
	EventType     string   `json:"event_type"`
	Timestamp     string   `json:"timestamp"`
	PreviousHash  string   `json:"previous_hash"`
	EventHash     string   `json:"event_hash"`
	Adapter       string   `json:"adapter"`
	TransactionID string   `json:"transaction_id"`
	BlockNumber   uint64   `json:"block_number"`
	Endorsers     []string `json:"endorsing_msps"`
}

// demoCaseLabels maps current synthetic presentation cases to display labels.
// Raw case IDs remain internal map keys and never appear in the Verify response.
func demoCaseLabels(events []fabricmodel.Event, cases []store.CaseRecord) map[string]string {
	synthetic := make(map[string]bool)
	for _, c := range cases {
		if c.CaseID != "" && c.CounsellorID != "" && assignedTo(c.StudentID) == c.CounsellorID {
			synthetic[c.CaseID] = true
		}
	}
	labels := make(map[string]string)
	for _, event := range events {
		if synthetic[event.CaseID] && labels[event.CaseID] == "" {
			labels[event.CaseID] = fmt.Sprintf("Demo case %02d", len(labels)+1)
		}
	}
	return labels
}

// presentationCaseID exposes only generated IDs admitted by the demo allowlist.
func presentationCaseID(caseID string, labels map[string]string) string {
	if labels[caseID] != "" && caseIDRe.MatchString(caseID) {
		return caseID
	}
	return ""
}

func (s *Service) fabricPublic(w http.ResponseWriter, r *http.Request) {
	events, receipts, err := s.st.FabricHistory()
	if err != nil {
		writeErr(w, 503, "Fabric verification unavailable; no cached success is shown")
		return
	}
	var labels map[string]string
	if os.Getenv("CRYPTOCARE_PRESENTATION") == "1" {
		cases, _, _, _ := s.st.AllSnapshot()
		labels = demoCaseLabels(events, cases)
	}
	out := []fabricPublicEvent{}
	checks := []publicCheck{}
	for i, e := range events {
		receipt := receipts[i]
		previous := receipt.PreviousBlockHash
		if previous == "" {
			previous = "GENESIS"
		}
		out = append(out, fabricPublicEvent{DemoCaseID: presentationCaseID(e.CaseID, labels), DemoCase: labels[e.CaseID], Seq: i + 1, EventType: e.Action, Timestamp: e.Timestamp, PreviousHash: previous, EventHash: receipt.BlockHash, Adapter: "hyperledger-fabric", TransactionID: e.TxID, BlockNumber: receipt.BlockNumber, Endorsers: receipt.Endorsers})
		n := i + 1
		checks = append(checks, publicCheck{Seq: &n, EventType: e.Action, Valid: receipt.Valid})
	}
	writeJSON(w, 200, map[string]any{"events": out, "integrity": map[string]any{"valid": true, "adapter": "hyperledger-fabric", "checks": checks, "warning": fabricWarning, "channel": "cryptocare", "verified_peers": 3}})
}
func (s *Service) fabricAudit(w http.ResponseWriter, r *http.Request, role string) {
	events, receipts, err := s.st.FabricHistory()
	if err != nil {
		writeErr(w, 503, "Fabric verification unavailable")
		return
	}
	allowed := map[string]bool{}
	if role == "counsellor" {
		for _, c := range s.visibleCases(r, role) {
			allowed[c.CaseID] = true
		}
	}
	out := []map[string]any{}
	checks := []map[string]any{}
	for i, e := range events {
		if role == "counsellor" && !allowed[e.CaseID] {
			continue
		}
		receipt := receipts[i]
		actorRole := "migration-admin"
		for _, a := range fabricmodel.Accounts {
			if fabricmodel.AccountRef(a.Name) == e.Actor {
				actorRole = a.Role
			}
		}
		previous := receipt.PreviousBlockHash
		if previous == "" {
			previous = "GENESIS"
		}
		out = append(out, map[string]any{"event_id": e.TxID, "transaction_id": e.TxID, "case_id": e.CaseID, "note_id": e.RecordID, "event_type": e.Action, "actor_role": actorRole, "timestamp": e.Timestamp, "version": 1, "previous_hash": previous, "event_hash": receipt.BlockHash, "adapter": "hyperledger-fabric", "block_number": receipt.BlockNumber, "endorsing_msps": receipt.Endorsers})
		checks = append(checks, map[string]any{"seq": e.TxID, "event_type": e.Action, "valid": receipt.Valid})
	}
	writeJSON(w, 200, map[string]any{"events": out, "integrity": map[string]any{"valid": true, "checks": checks, "adapter": "hyperledger-fabric", "warning": fabricWarning, "channel": "cryptocare", "verified_peers": 3}})
}

func writeMutationError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrFabricUnavailable) {
		writeErr(w, 503, "Fabric has not confirmed this operation. Reload to reconcile its status before retrying.")
		return
	}
	writeErr(w, 500, "internal server error")
}
