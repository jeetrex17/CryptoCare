package httpsvc

import (
	"cryptocare-demo/internal/audit"
	"cryptocare-demo/internal/store"
	"errors"
)

// integrity verifies both chain links and coverage, binding records by type AND identifier.
func (s *Service) integrity() ([]audit.Event, []audit.CheckResult, bool) {
	cs, rs, ns, events, approved, consent, authorityRequests, consentRequests := s.st.VerificationSnapshot()
	checks := audit.CheckChain(events)
	valid := true
	records := map[string]string{}
	types := map[string]string{}
	for _, c := range cs {
		k := "case:" + c.CaseID
		records[k] = hashEnvelope(c.EnvelopeJSON)
		types[k] = "CASE_CREATED"
	}
	for _, c := range rs {
		k := "ref:" + c.CaseID
		records[k] = hashEnvelope(c.EnvelopeJSON)
		types[k] = "CASE_REFERRED"
	}
	for _, c := range ns {
		k := "note:" + c.CaseID + ":" + c.NoteID
		records[k] = hashEnvelope(c.EnvelopeJSON)
		types[k] = "CASE_NOTE_ADDED"
	}
	for _, r := range authorityRequests {
		k := "authority:" + r.RequestID
		records[k] = store.AuthorityRequestHash(r)
		types[k] = "AUTHORITY_REQUEST_CREATED"
	}
	for _, p := range consentRequests {
		k := "proposal:" + p.CaseID + ":" + p.ProposalID
		records[k] = store.ConsentRequestHash(p, authorityRequests[p.AuthorityRequestID])
		types[k] = "REFERRAL_CONSENT_REQUESTED"
	}
	covered := map[string]bool{}
	for i, e := range events {
		k := ""
		switch e.EventType {
		case "AUTHORITY_REQUEST_CREATED":
			k = "authority:" + e.NoteID
		case "REFERRAL_CONSENT_REQUESTED":
			k = "proposal:" + e.CaseID + ":" + e.NoteID
		case "CASE_CREATED", "CASE_UPDATED":
			k = "case:" + e.CaseID
		case "CASE_REFERRED":
			k = "ref:" + e.CaseID
		case "CASE_NOTE_ADDED":
			k = "note:" + e.CaseID + ":" + e.NoteID
		}
		if k != "" {
			h, ok := records[k]
			if !ok || h != e.CiphertextHash {
				checks[i].Valid = false
			} else if types[k] == e.EventType {
				covered[k] = true
			}
		}
		if !checks[i].Valid {
			valid = false
		}
	}
	for k := range records {
		if !covered[k] {
			valid = false
			checks = append(checks, audit.CheckResult{Seq: "coverage-" + k, EventType: types[k], Valid: false})
		}
	}
	for _, c := range cs {
		lastType, lastHash := "", ""
		for _, e := range events {
			if e.CaseID == c.CaseID && (e.EventType == "REFERRAL_CONSENT_GRANTED" || e.EventType == "REFERRAL_CONSENT_REVOKED") {
				lastType = e.EventType
				lastHash = e.CiphertextHash
			}
		}
		granted := consent[c.CaseID]
		env := approved[c.CaseID]
		if granted != (lastType == "REFERRAL_CONSENT_GRANTED") || granted && (env == "" || lastHash != hashEnvelope(env)) || !granted && env != "" {
			valid = false
			checks = append(checks, audit.CheckResult{Seq: "coverage-consent:" + c.CaseID, EventType: "REFERRAL_CONSENT_GRANTED", Valid: false})
		}
	}
	for _, ref := range rs {
		if approved[ref.CaseID] != ref.EnvelopeJSON || !consent[ref.CaseID] {
			valid = false
			checks = append(checks, audit.CheckResult{Seq: "coverage-consent:" + ref.CaseID, EventType: "CASE_REFERRED", Valid: false})
		}
	}
	return events, checks, valid
}

// ValidateForMigration checks the legacy journal before its explicit checkpoint.
// It proves local self-consistency, not historical Fabric endorsement.
func (s *Service) ValidateForMigration() error {
	_, _, valid := s.integrity()
	if !valid {
		return errors.New("legacy ciphertext/audit coverage is inconsistent; refusing Fabric migration")
	}
	return nil
}
