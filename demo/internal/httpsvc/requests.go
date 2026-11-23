package httpsvc

import (
	"cryptocare-demo/internal/enrollment"
	"cryptocare-demo/internal/store"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
)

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
	for _, mentor := range enrollment.Counsellors {
		if mentor.ID == c {
			name = mentor.Name
		}
	}
	return map[string]string{"id": c, "name": name, "role": "Assigned counsellor"}
}

// Retired endpoints deliberately expose neither enrollment nor historical targeting.
func (s *Service) authorityRequests(w http.ResponseWriter, r *http.Request, role string) {
	writeErr(w, http.StatusGone, "Authority requests are retired; counsellors initiate private referrals")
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
		_, p := s.st.RequestSnapshot()
		proposal, ok := p[c.CaseID]
		if !ok {
			writeJSON(w, 200, map[string]any{"request": nil})
			return
		}
		writeJSON(w, 200, map[string]any{"request": map[string]any{"proposal_id": proposal.ProposalID, "legacy_identity_request": proposal.AuthorityRequestID != "", "envelope": json.RawMessage(proposal.EnvelopeJSON)}})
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
		if req.AuthorityRequestID != "" {
			writeErr(w, 400, "do not attach an Authority request; the counsellor initiates this referral")
			return
		}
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
		writeErr(w, 409, "a counsellor-initiated proposal for this exact case is required")
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, 404, "no matching case")
	case errors.Is(err, store.ErrConflict), errors.Is(err, store.ErrReleased):
		writeErr(w, 409, "draft is approved, released, duplicated or out of date; reload before editing")
	default:
		writeMutationError(w, err)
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
	for _, c := range enrollment.Counsellors {
		if c.ID == id {
			p["name"] = c.Name
		}
	}
	if role == "authority" {
		p["name"] = "Academic Support Office"
	}
	return p
}

func (s *Service) authorityStudents(w http.ResponseWriter, r *http.Request, role string) {
	writeErr(w, http.StatusGone, "student identities are unavailable to Authority")
}
func (s *Service) targetedForCase(c store.CaseRecord) bool {
	_, p := s.st.RequestSnapshot()
	req, ok := p[c.CaseID]
	return ok && req.AuthorityRequestID == ""
}
