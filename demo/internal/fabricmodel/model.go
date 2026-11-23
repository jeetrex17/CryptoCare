// Package fabricmodel contains the deterministic, ciphertext-free ledger policy.
// It is shared by chaincode and projection validation; Fabric executes the policy
// independently under the transaction signer's MSP identity.
package fabricmodel

import (
	"crypto/sha256"
	"cryptocare-demo/internal/enrollment"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

type Account struct {
	Name, Role, MSP, CN string
	User                int
}

var Accounts = []Account{
	{"counsellor", "counsellor", "CareMSP", "User1@care.cryptocare.local", 1},
	{"counsellor-2", "counsellor", "CareMSP", "User2@care.cryptocare.local", 2},
	{"student", "student", "CareMSP", "User3@care.cryptocare.local", 3},
	{"student-2", "student", "CareMSP", "User4@care.cryptocare.local", 4},
	{"student-3", "student", "CareMSP", "User5@care.cryptocare.local", 5},
	{"case-admin", "case-admin", "CareMSP", "User6@care.cryptocare.local", 6},
	{"authority", "authority", "AdministrationMSP", "User1@administration.cryptocare.local", 1},
	{"oversight", "oversight", "OversightMSP", "User1@oversight.cryptocare.local", 1},
}

func init() {
	for _, c := range enrollment.Counsellors {
		Accounts = append(Accounts, Account{c.ID, "counsellor", "CareMSP", enrollment.CN(c.User), c.User})
	}
	for _, st := range enrollment.Students {
		Accounts = append(Accounts, Account{st.ID, "student", "CareMSP", enrollment.CN(st.User), st.User})
	}
}

type Actor struct {
	Ref  string `json:"ref"`
	Role string `json:"role"`
}

func Hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func AccountRef(name string) string {
	for _, a := range Accounts {
		if a.Name == name {
			return Hash([]byte(a.MSP + "|" + a.CN))
		}
	}
	return ""
}
func Identity(msp, cn string) (Actor, error) {
	for _, a := range Accounts {
		if a.MSP == msp && a.CN == cn {
			return Actor{AccountRef(a.Name), a.Role}, nil
		}
	}
	if msp == "CareMSP" && cn == "Admin@care.cryptocare.local" {
		return Actor{Hash([]byte(msp + "|" + cn)), "migration-admin"}, nil
	}
	return Actor{}, errors.New("unregistered application identity")
}
func Assigned(student string) string {
	for _, st := range enrollment.Students {
		if student == AccountRef(st.ID) {
			return AccountRef(st.Counsellor)
		}
	}
	if student == AccountRef("student") || student == AccountRef("student-2") {
		return AccountRef("counsellor")
	}
	if student == AccountRef("student-3") {
		return AccountRef("counsellor-2")
	}
	return ""
}
func role(ref string) string {
	for _, a := range Accounts {
		if AccountRef(a.Name) == ref {
			return a.Role
		}
	}
	return ""
}

type Case struct {
	Hash       string `json:"hash"`
	Student    string `json:"student"`
	Counsellor string `json:"counsellor"`
}
type Note struct {
	CaseID string `json:"case_id"`
	Hash   string `json:"hash"`
}
type Request struct {
	Student    string `json:"student"`
	Counsellor string `json:"counsellor"`
	Hash       string `json:"hash"`
}
type Proposal struct {
	CaseID    string `json:"case_id"`
	RequestID string `json:"request_id"`
	Hash      string `json:"hash"`
}
type Approval struct {
	ProposalID string `json:"proposal_id"`
	Hash       string `json:"hash"`
}
type Event struct {
	Action    string `json:"action"`
	CaseID    string `json:"case_id,omitempty"`
	RecordID  string `json:"record_id,omitempty"`
	Hash      string `json:"hash"`
	Actor     string `json:"actor"`
	TxID      string `json:"tx_id"`
	Timestamp string `json:"timestamp"`
}
type State struct {
	Event        Event               `json:"event"`
	Dataset      string              `json:"dataset"`
	Version      uint64              `json:"version"`
	SnapshotHash string              `json:"snapshot_hash"`
	Cases        map[string]Case     `json:"cases"`
	Notes        map[string]Note     `json:"notes"`
	Requests     map[string]Request  `json:"requests"`
	Proposals    map[string]Proposal `json:"proposals"`
	Current      map[string]string   `json:"current"`
	Approvals    map[string]Approval `json:"approvals"`
	Referrals    map[string]string   `json:"referrals"`
}

func Empty(dataset string) State {
	return State{Dataset: dataset, Cases: map[string]Case{}, Notes: map[string]Note{}, Requests: map[string]Request{}, Proposals: map[string]Proposal{}, Current: map[string]string{}, Approvals: map[string]Approval{}, Referrals: map[string]string{}}
}

type Command struct {
	Dataset         string `json:"dataset"`
	ExpectedVersion uint64 `json:"expected_version"`
	Action          string `json:"action"`
	SnapshotHash    string `json:"snapshot_hash"`
	CaseID          string `json:"case_id,omitempty"`
	NoteID          string `json:"note_id,omitempty"`
	RequestID       string `json:"request_id,omitempty"`
	ProposalID      string `json:"proposal_id,omitempty"`
	Replaces        string `json:"replaces,omitempty"`
	Student         string `json:"student,omitempty"`
	Counsellor      string `json:"counsellor,omitempty"`
	Hash            string `json:"hash,omitempty"`
}

var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func id(kind, value string) bool {
	return regexp.MustCompile(`^` + kind + `_[0-9a-f]{32}$`).MatchString(value)
}
func Validate(s State) error {
	if !digest.MatchString(s.Dataset) || !digest.MatchString(s.SnapshotHash) {
		return errors.New("invalid dataset commitment")
	}
	if s.Cases == nil || s.Notes == nil || s.Requests == nil || s.Proposals == nil || s.Current == nil || s.Approvals == nil || s.Referrals == nil {
		return errors.New("incomplete ledger state")
	}
	seen := map[string]bool{}
	for key, c := range s.Cases {
		if !id("case", key) || !digest.MatchString(c.Hash) || role(c.Student) != "student" || role(c.Counsellor) != "counsellor" || Assigned(c.Student) != c.Counsellor || seen[c.Student] {
			return errors.New("invalid case ownership/hash")
		}
		seen[c.Student] = true
	}
	for key, n := range s.Notes {
		if !id("note", key) || !digest.MatchString(n.Hash) || s.Cases[n.CaseID].Student == "" {
			return errors.New("invalid note")
		}
	}
	for key, r := range s.Requests {
		if !id("request", key) || !digest.MatchString(r.Hash) || role(r.Counsellor) != "counsellor" || r.Student != "" && Assigned(r.Student) != r.Counsellor {
			return errors.New("invalid request")
		}
	}
	for key, p := range s.Proposals {
		if !id("proposal", key) || !digest.MatchString(p.Hash) || s.Cases[p.CaseID].Student == "" || p.RequestID != "" && s.Requests[p.RequestID].Counsellor != s.Cases[p.CaseID].Counsellor {
			return errors.New("invalid proposal")
		}
	}
	for cid, pid := range s.Current {
		source := s.Requests[s.Proposals[pid].RequestID]
		if s.Cases[cid].Student == "" || s.Proposals[pid].CaseID != cid || source.Student != "" && source.Student != s.Cases[cid].Student {
			return errors.New("invalid current proposal")
		}
	}
	for cid, a := range s.Approvals {
		if s.Cases[cid].Student == "" || !digest.MatchString(a.Hash) || a.ProposalID != s.Current[cid] {
			return errors.New("invalid approval")
		}
	}
	for cid, h := range s.Referrals {
		if s.Cases[cid].Student == "" || !digest.MatchString(h) || s.Approvals[cid].Hash != h {
			return errors.New("invalid released commitment")
		}
	}
	return nil
}
func Apply(old State, c Command, actor Actor) (State, error) {
	if c.Dataset != old.Dataset || c.ExpectedVersion != old.Version {
		return State{}, errors.New("stale ledger version")
	}
	if !digest.MatchString(c.SnapshotHash) {
		return State{}, errors.New("invalid snapshot commitment")
	}
	b, _ := json.Marshal(old)
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return State{}, err
	}
	fail := func(message string) (State, error) { return State{}, errors.New(message) }
	cs, exists := s.Cases[c.CaseID]
	own := exists && actor.Role == "counsellor" && actor.Ref == cs.Counsellor
	targeted := func(pid string) bool {
		p, ok := s.Proposals[pid]
		return ok && p.CaseID == c.CaseID && p.RequestID == ""
	}
	if c.Action != "REFERRAL_CONSENT_REVOKED" && !digest.MatchString(c.Hash) {
		return fail("invalid content commitment")
	}
	switch c.Action {
	case "CASE_CREATED":
		if !id("case", c.CaseID) || exists || actor.Role != "counsellor" || actor.Ref != c.Counsellor || Assigned(c.Student) != c.Counsellor || c.Student == "" {
			return fail("case creation not authorized")
		}
		for _, v := range s.Cases {
			if v.Student == c.Student {
				return fail("student already has a case")
			}
		}
		s.Cases[c.CaseID] = Case{c.Hash, c.Student, c.Counsellor}
	case "CASE_NOTE_ADDED":
		if !own || !id("note", c.NoteID) {
			return fail("note not authorized")
		}
		if _, ok := s.Notes[c.NoteID]; ok {
			return fail("duplicate note")
		}
		s.Notes[c.NoteID] = Note{c.CaseID, c.Hash}
	case "AUTHORITY_REQUEST_CREATED":
		return fail("Authority-initiated requests are retired")
	case "REFERRAL_CONSENT_REQUESTED":
		if !own || c.RequestID != "" || s.Referrals[c.CaseID] != "" || !id("proposal", c.ProposalID) {
			return fail("draft not authorized for this student")
		}
		if _, ok := s.Proposals[c.ProposalID]; ok {
			return fail("immutable proposal identity reused")
		}
		if current := s.Current[c.CaseID]; current != "" {
			if c.Replaces != current || s.Approvals[c.CaseID].Hash != "" {
				return fail("approved or stale draft cannot change")
			}
		} else if c.Replaces != "" {
			return fail("no draft to replace")
		}
		s.Proposals[c.ProposalID] = Proposal{c.CaseID, c.RequestID, c.Hash}
		s.Current[c.CaseID] = c.ProposalID
		delete(s.Approvals, c.CaseID)
	case "REFERRAL_CONSENT_GRANTED", "REFERRAL_CONSENT_REVOKED":
		if !exists || actor.Role != "student" || actor.Ref != cs.Student || s.Referrals[c.CaseID] != "" || c.ProposalID == "" || c.ProposalID != s.Current[c.CaseID] || c.Action == "REFERRAL_CONSENT_GRANTED" && !targeted(c.ProposalID) {
			return fail("consent not authorized for current proposal")
		}
		if c.Action == "REFERRAL_CONSENT_GRANTED" {
			s.Approvals[c.CaseID] = Approval{c.ProposalID, c.Hash}
		} else {
			delete(s.Approvals, c.CaseID)
		}
	case "CASE_REFERRED":
		approval := s.Approvals[c.CaseID]
		if !own || s.Referrals[c.CaseID] != "" || approval.Hash == "" || approval.Hash != c.Hash || approval.ProposalID != s.Current[c.CaseID] || !targeted(approval.ProposalID) {
			return fail("current exact student consent required for release")
		}
		s.Referrals[c.CaseID] = c.Hash
	default:
		return fail("unknown workflow transition")
	}
	s.Version++
	s.SnapshotHash = c.SnapshotHash
	s.Event = Event{Action: c.Action, CaseID: c.CaseID, Hash: c.Hash, Actor: actor.Ref}
	if c.NoteID != "" {
		s.Event.RecordID = c.NoteID
	}
	if c.ProposalID != "" {
		s.Event.RecordID = c.ProposalID
	}
	if c.RequestID != "" && c.Action == "AUTHORITY_REQUEST_CREATED" {
		s.Event.RecordID = c.RequestID
	}
	if err := Validate(s); err != nil {
		return State{}, fmt.Errorf("invalid resulting state: %w", err)
	}
	return s, nil
}

// SameProjection compares commitments and ownership, excluding the ledger counter.
func SameProjection(a, b State) bool {
	a.Version = 0
	b.Version = 0
	a.Event = Event{}
	b.Event = Event{}
	aa, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return string(aa) == string(bb)
}
