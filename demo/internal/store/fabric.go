package store

import (
	"cryptocare-demo/internal/fabricledger"
	"cryptocare-demo/internal/fabricmodel"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type fabricAnchor struct {
	client *fabricledger.Client
	head   fabricmodel.State
}

func snapshotBytes(f file) ([]byte, error) { normalized := f.clone(); return json.Marshal(normalized) }
func dataset(f file) string                { return fabricmodel.Hash([]byte(f.Generation + "|" + f.KeyBinding)) }
func projection(f file) (fabricmodel.State, error) {
	s := fabricmodel.Empty(dataset(f))
	b, err := snapshotBytes(f)
	if err != nil {
		return s, err
	}
	s.SnapshotHash = fabricmodel.Hash(b)
	cs, rs, ns, _ := (&Store{data: f}).allSnapshotLocked()
	for _, c := range cs {
		s.Cases[c.CaseID] = fabricmodel.Case{Hash: fabricmodel.Hash([]byte(c.EnvelopeJSON)), Student: fabricmodel.AccountRef(c.StudentID), Counsellor: fabricmodel.AccountRef(c.CounsellorID)}
	}
	for _, n := range ns {
		s.Notes[n.NoteID] = fabricmodel.Note{CaseID: n.CaseID, Hash: fabricmodel.Hash([]byte(n.EnvelopeJSON))}
	}
	for id, r := range f.AuthorityRequests {
		s.Requests[id] = fabricmodel.Request{Student: fabricmodel.AccountRef(r.StudentID), Counsellor: fabricmodel.AccountRef(r.CounsellorID), Hash: AuthorityRequestHash(r)}
	}
	for key, p := range f.ConsentRequests {
		s.Proposals[p.ProposalID] = fabricmodel.Proposal{CaseID: p.CaseID, RequestID: p.AuthorityRequestID, Hash: ConsentRequestHash(p, f.AuthorityRequests[p.AuthorityRequestID])}
		if key == p.CaseID {
			s.Current[p.CaseID] = p.ProposalID
		}
	}
	for cid, granted := range f.Consent {
		if granted {
			s.Approvals[cid] = fabricmodel.Approval{ProposalID: s.Current[cid], Hash: fabricmodel.Hash([]byte(f.Approved[cid]))}
		}
	}
	for _, r := range rs {
		s.Referrals[r.CaseID] = fabricmodel.Hash([]byte(r.EnvelopeJSON))
	}
	return s, fabricmodel.Validate(s)
}
func durableWrite(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".cryptocare-pending-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// AttachFabric refuses an unregistered populated journal unless migration is
// explicitly authorized. The checkpoint imports current commitments, not a
// fictional reconstruction of historical Fabric transactions.
func (s *Store) AttachFabric(client *fabricledger.Client, allowMigration bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fabric = &fabricAnchor{client: client}
	if err := s.reconcileLocked(); err == nil {
		return nil
	} else if !errors.Is(err, fabricledger.ErrNotFound) {
		s.fabric = nil
		return err
	}
	p, err := projection(s.data)
	if err != nil {
		s.fabric = nil
		return err
	}
	populated := len(s.data.AuditEvents) > 0
	if populated && !allowMigration {
		s.fabric = nil
		return errors.New("populated database requires explicit Fabric migration; retain its matching key vault and back it up first")
	}
	head, err := client.Initialize(p)
	if err != nil {
		s.fabric = nil
		return err
	}
	s.fabric.head = head
	return nil
}
func (s *Store) CheckLedger() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fabric == nil {
		return nil
	}
	return s.reconcileLocked()
}
func (s *Store) reconcileLocked() error {
	head, err := s.fabric.client.Read(dataset(s.data))
	if err != nil {
		return err
	}
	pendingPath := s.path + ".fabric-pending.json"
	if b, err := os.ReadFile(pendingPath); err == nil {
		var pending file
		if err = json.Unmarshal(b, &pending); err != nil {
			return fmt.Errorf("invalid prepared Fabric snapshot: %w", err)
		}
		prepared, err := projection(pending)
		if err != nil {
			return err
		}
		if fabricmodel.SameProjection(prepared, head) {
			if err = durableWrite(s.path, b); err != nil {
				return err
			}
			s.data = pending
			if err = os.Remove(pendingPath); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var persisted file
	if err = json.Unmarshal(raw, &persisted); err != nil {
		return err
	}
	local, err := projection(persisted)
	if err != nil {
		return err
	}
	if !fabricmodel.SameProjection(local, head) {
		return errors.New("local encrypted snapshot differs from committed Fabric state; restore its matching prepared snapshot/backup")
	}
	s.data = persisted
	// If an interrupted submission did not commit, safely retire its preparation.
	if err = os.Remove(pendingPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.fabric.head = head
	return nil
}
func commandFor(old, next file, head fabricmodel.State) (fabricmodel.Command, string, error) {
	if len(next.AuditEvents) <= len(old.AuditEvents) {
		return fabricmodel.Command{}, "", errors.New("Fabric mutation must append a workflow event")
	}
	event := next.AuditEvents[len(next.AuditEvents)-1]
	p, err := projection(next)
	if err != nil {
		return fabricmodel.Command{}, "", err
	}
	c := fabricmodel.Command{Dataset: head.Dataset, ExpectedVersion: head.Version, Action: event.EventType, SnapshotHash: p.SnapshotHash, CaseID: event.CaseID, Hash: event.CiphertextHash}
	account := ""
	owner, _ := findCase(&next, event.CaseID)
	switch event.EventType {
	case "CASE_CREATED":
		c.Student = fabricmodel.AccountRef(owner.StudentID)
		c.Counsellor = fabricmodel.AccountRef(owner.CounsellorID)
		account = owner.CounsellorID
	case "CASE_NOTE_ADDED":
		c.NoteID = event.NoteID
		account = owner.CounsellorID
	case "AUTHORITY_REQUEST_CREATED":
		r := next.AuthorityRequests[event.NoteID]
		c.RequestID = r.RequestID
		c.Student = fabricmodel.AccountRef(r.StudentID)
		c.Counsellor = fabricmodel.AccountRef(r.CounsellorID)
		account = "authority"
	case "REFERRAL_CONSENT_REQUESTED":
		r := next.ConsentRequests[event.CaseID]
		c.ProposalID = r.ProposalID
		c.RequestID = r.AuthorityRequestID
		c.Replaces = old.ConsentRequests[event.CaseID].ProposalID
		account = owner.CounsellorID
	case "REFERRAL_CONSENT_GRANTED", "REFERRAL_CONSENT_REVOKED":
		c.ProposalID = next.ConsentRequests[event.CaseID].ProposalID
		account = owner.StudentID
	case "CASE_REFERRED":
		account = owner.CounsellorID
	default:
		return c, "", errors.New("unsupported Fabric workflow mutation")
	}
	a := fabricmodel.Actor{Ref: fabricmodel.AccountRef(account)}
	for _, id := range fabricmodel.Accounts {
		if id.Name == account {
			a.Role = id.Role
		}
	}
	expected, err := fabricmodel.Apply(head, c, a)
	if err != nil {
		return c, account, err
	}
	if !fabricmodel.SameProjection(expected, p) {
		return c, account, errors.New("local mutation changes more than its authorized Fabric transition")
	}
	return c, account, nil
}
func (s *Store) commitFabricLocked(old file) error {
	if err := s.fabric.clientCheck(old); err != nil {
		return err
	}
	command, account, err := commandFor(old, s.data, s.fabric.head)
	if err != nil {
		return err
	}
	b, err := snapshotBytes(s.data)
	if err != nil {
		return err
	}
	if err = durableWrite(s.path+".fabric-pending.json", b); err != nil {
		return err
	}
	head, err := s.fabric.client.Commit(command, account)
	if err != nil {
		return err
	}
	p, err := projection(s.data)
	if err != nil {
		return err
	}
	if !fabricmodel.SameProjection(head, p) {
		return errors.New("Fabric commit does not match prepared encrypted snapshot")
	}
	// The durable preparation remains available if this cache installation fails.
	if err = durableWrite(s.path, b); err != nil {
		return err
	}
	if err = os.Remove(s.path + ".fabric-pending.json"); err != nil {
		return err
	}
	s.fabric.head = head
	return nil
}
func (a *fabricAnchor) clientCheck(f file) error {
	head, err := a.client.Read(dataset(f))
	if err != nil {
		return err
	}
	p, err := projection(f)
	if err != nil {
		return err
	}
	if !fabricmodel.SameProjection(p, head) {
		return errors.New("Fabric head changed or encrypted cache mismatches")
	}
	a.head = head
	return nil
}
func (s *Store) FabricEnabled() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.fabric != nil }
func (s *Store) FabricHistory() ([]fabricmodel.Event, []fabricledger.Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fabric == nil {
		return nil, nil, errors.New("Fabric not attached")
	}
	if err := s.reconcileLocked(); err != nil {
		return nil, nil, err
	}
	events, err := s.fabric.client.History(s.fabric.head.Dataset)
	if err != nil {
		return nil, nil, err
	}
	receipts := make([]fabricledger.Receipt, 0, len(events))
	for _, e := range events {
		r, err := s.fabric.client.Receipt(e.TxID)
		if err != nil {
			return nil, nil, err
		}
		receipts = append(receipts, r)
	}
	return events, receipts, nil
}
