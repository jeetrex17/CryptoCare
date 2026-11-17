package httpsvc

import (
	"cryptocare-demo/internal/store"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

var requestIDRe = regexp.MustCompile(`^request_[0-9a-f]{32}$`)
var proposalIDRe = regexp.MustCompile(`^proposal_[0-9a-f]{32}$`)

func assignedCounsellor(id string) any {
	c := assignedTo(id)
	if c == "" {
		return nil
	}
	name := "Dr. Asha Mehta"
	if c == "counsellor-2" {
		name = "Dr. Rohan Desai"
	}
	return map[string]string{"id": c, "name": name, "role": "Assigned counsellor"}
}
func (s *Service) authorityRequests(w http.ResponseWriter, r *http.Request, role string) {
	if role != "authority" && role != "counsellor" {
		writeErr(w, 403, "authority and counsellor only")
		return
	}
	switch r.Method {
	case "GET":
		_, refs, _, _, _, consent, all, proposals := s.st.VerificationSnapshot()
		out := []map[string]any{}
		for _, req := range all {
			if role == "authority" || req.CounsellorID == accountID(r) {
				status, releasedCase := "requested", ""
				for key, proposal := range proposals {
					if key == proposal.CaseID && proposal.AuthorityRequestID == req.RequestID {
						status = "awaiting_consent"
						if consent[proposal.CaseID] {
							status = "approved"
						}
					}
				}
				for _, ref := range refs {
					if proposals[ref.CaseID].AuthorityRequestID == req.RequestID {
						status = "released"
						releasedCase = ref.CaseID
					}
				}
				item := map[string]any{"request_id": req.RequestID, "student_id": req.StudentID, "counsellor_id": req.CounsellorID, "message": req.Message, "status": status}
				if releasedCase != "" {
					item["released_case_id"] = releasedCase
				}
				out = append(out, item)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["request_id"].(string) < out[j]["request_id"].(string) })
		writeJSON(w, 200, map[string]any{"requests": out})
	case "POST":
		if role != "authority" {
			writeErr(w, 403, "only Authority initiates requests")
			return
		}
		b, ok := readBody(w, r)
		if !ok {
			return
		}
		var req store.AuthorityRequest
		if !decode(w, b, &req) {
			return
		}
		req.Message = strings.TrimSpace(req.Message)
		st, found := enrolledStudent(req.StudentID)
		if !found || !requestIDRe.MatchString(req.RequestID) || len(req.Message) == 0 || len(req.Message) > 2000 {
			writeErr(w, 400, "known student, request ID and purpose of 1–2000 bytes required")
			return
		}
		assigned := assignedTo(st.ID)
		if req.CounsellorID != "" && req.CounsellorID != assigned {
			writeErr(w, 403, "student must be routed to their assigned counsellor")
			return
		}
		req.StudentID = st.ID
		req.CounsellorID = assigned
		if err := s.st.CreateAuthorityRequest(req); err != nil {
			requestStoreError(w, err)
			return
		}
		writeJSON(w, 201, map[string]any{"request": req})
	default:
		writeErr(w, 405, "GET or POST")
	}
}
func (s *Service) consentRequest(w http.ResponseWriter, r *http.Request, role string) {
	switch r.Method {
	case "GET":
		if role != "student" && role != "counsellor" {
			writeErr(w, 403, "case participants only")
			return
		}
		c, ok := s.selectedCase(r, role)
		if !ok {
			writeErr(w, 404, "no matching case")
			return
		}
		a, p := s.st.RequestSnapshot()
		proposal, ok := p[c.CaseID]
		if !ok || a[proposal.AuthorityRequestID].StudentID != c.StudentID {
			writeJSON(w, 200, map[string]any{"request": nil})
			return
		}
		writeJSON(w, 200, map[string]any{"request": map[string]any{"proposal_id": proposal.ProposalID, "authority_request": a[proposal.AuthorityRequestID], "envelope": json.RawMessage(proposal.EnvelopeJSON)}})
	case "POST":
		if role != "counsellor" {
			writeErr(w, 403, "assigned counsellor only")
			return
		}
		b, ok := readBody(w, r)
		if !ok {
			return
		}
		var req struct {
			CaseID             string          `json:"case_id"`
			ProposalID         string          `json:"proposal_id"`
			ReplacesProposalID string          `json:"replaces_proposal_id"`
			AuthorityRequestID string          `json:"authority_request_id"`
			Envelope           json.RawMessage `json:"envelope"`
		}
		if !decode(w, b, &req) {
			return
		}
		if !s.ownsCase(w, r, role, req.CaseID) {
			return
		}
		c, _ := s.st.GetCase(req.CaseID)
		if !proposalIDRe.MatchString(req.ProposalID) {
			writeErr(w, 400, "random proposal_id required")
			return
		}
		if err := validateEnvelope(req.Envelope, c.StudentID, c.CounsellorID); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		ev, err := s.st.CreateConsentRequest(store.ConsentRequest{CaseID: req.CaseID, ProposalID: req.ProposalID, AuthorityRequestID: req.AuthorityRequestID, EnvelopeJSON: string(req.Envelope)}, role, req.ReplacesProposalID)
		if err != nil {
			requestStoreError(w, err)
			return
		}
		writeJSON(w, 201, map[string]any{"event": ev})
	default:
		writeErr(w, 405, "GET or POST")
	}
}
func requestStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNoRequest):
		writeErr(w, 409, "an Authority request for this exact student and assigned counsellor is required")
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "no matching case")
	case errors.Is(err, store.ErrConflict), errors.Is(err, store.ErrReleased):
		writeErr(w, 409, "draft is approved, released, duplicated or out of date; reload before editing")
	default:
		writeErr(w, 500, "internal server error")
	}
}

func accountProfile(id, role string) map[string]string {
	p := map[string]string{"name": id, "role": role, "account_id": id}
	for _, st := range students {
		if st.ID == id {
			p["name"] = st.Name
			p["student_number"] = st.StudentNumber
		}
	}
	if id == "counsellor" {
		p["name"] = "Dr. Asha Mehta"
	}
	if id == "counsellor-2" {
		p["name"] = "Dr. Rohan Desai"
	}
	if role == "authority" {
		p["name"] = "Academic Support Office"
	}
	return p
}

func enrolledStudent(id string) (studentAccount, bool) {
	for _, st := range students {
		if st.ID == strings.TrimSpace(id) || st.StudentNumber == strings.TrimSpace(id) {
			return st, true
		}
	}
	return studentAccount{}, false
}

// Authority can select enrolled students, never infer case existence or read counselling records from the directory.
func (s *Service) authorityStudents(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != "GET" {
		writeErr(w, 405, "GET only")
		return
	}
	if role != "authority" {
		writeErr(w, 403, "Authority only")
		return
	}
	out := []map[string]any{}
	for _, st := range students {
		out = append(out, map[string]any{"id": st.ID, "name": st.Name, "student_number": st.StudentNumber, "counsellor": assignedCounsellor(st.ID)})
	}
	writeJSON(w, 200, map[string]any{"students": out})
}
func (s *Service) targetedForCase(c store.CaseRecord) bool {
	a, p := s.st.RequestSnapshot()
	req, ok := p[c.CaseID]
	return ok && a[req.AuthorityRequestID].StudentID == c.StudentID && a[req.AuthorityRequestID].CounsellorID == c.CounsellorID
}
