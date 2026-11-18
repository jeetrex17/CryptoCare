package fabricledger

import (
	"crypto/rand"
	"cryptocare-demo/internal/fabricmodel"
	"encoding/hex"
	"os"
	"sync"
	"testing"
)

func randomID(prefix string) string {
	b := make([]byte, 16)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
func TestRealFabricWorkflowAndEndorsements(t *testing.T) {
	config := os.Getenv("CRYPTOCARE_FABRIC_CONFIG")
	if config == "" {
		t.Skip("real Fabric integration requires CRYPTOCARE_FABRIC_CONFIG; no simulated replacement is run")
	}
	c, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := fabricmodel.Empty(fabricmodel.Hash([]byte(randomID("integration"))))
	s.SnapshotHash = fabricmodel.Hash([]byte("empty fixture"))
	s, err = c.Initialize(s)
	if err != nil {
		t.Fatal(err)
	}
	apply := func(command fabricmodel.Command, account string, want bool) {
		t.Helper()
		command.Dataset = s.Dataset
		command.ExpectedVersion = s.Version
		command.SnapshotHash = fabricmodel.Hash([]byte(randomID("snapshot")))
		head, err := c.Commit(command, account)
		if want {
			if err != nil {
				t.Fatalf("%s as %s: %v", command.Action, account, err)
			}
			if head.Version != s.Version+1 {
				t.Fatal("missing Fabric commit")
			}
			s = head
		} else {
			if err == nil {
				t.Fatalf("unauthorized %s as %s accepted", command.Action, account)
			}
			head, err = c.Read(s.Dataset)
			if err != nil {
				t.Fatal(err)
			}
			if head.Version != s.Version || head.SnapshotHash != s.SnapshotHash {
				t.Fatal("rejection changed committed state")
			}
		}
	}
	cid, rid, pid, pid2 := randomID("case_"), randomID("request_"), randomID("proposal_"), randomID("proposal_")
	h := fabricmodel.Hash([]byte("encrypted record"))
	caseCommand := fabricmodel.Command{Action: "CASE_CREATED", CaseID: cid, Hash: h, Student: fabricmodel.AccountRef("student"), Counsellor: fabricmodel.AccountRef("counsellor")}
	apply(caseCommand, "authority", false)
	apply(caseCommand, "counsellor-2", false)
	apply(caseCommand, "counsellor", true)
	apply(fabricmodel.Command{Action: "REFERRAL_CONSENT_REVOKED", CaseID: cid}, "student", false)
	apply(fabricmodel.Command{Action: "CASE_NOTE_ADDED", CaseID: cid, NoteID: randomID("note_"), Hash: h}, "student", false)
	request := fabricmodel.Command{Action: "AUTHORITY_REQUEST_CREATED", RequestID: rid, Student: fabricmodel.AccountRef("student"), Counsellor: fabricmodel.AccountRef("counsellor"), Hash: h}
	apply(request, "student", false)
	apply(request, "authority", false)
	draft := fabricmodel.Command{Action: "REFERRAL_CONSENT_REQUESTED", CaseID: cid, ProposalID: pid, RequestID: rid, Hash: h}
	apply(draft, "counsellor", false)
	draft.RequestID = ""
	apply(draft, "authority", false)
	apply(draft, "student", false)
	apply(draft, "counsellor-2", false)
	apply(draft, "counsellor", true)
	approval := fabricmodel.Command{Action: "REFERRAL_CONSENT_GRANTED", CaseID: cid, ProposalID: pid, Hash: h}
	apply(approval, "authority", false)
	apply(approval, "student-2", false)
	apply(approval, "student", true)
	revised := draft
	revised.Replaces = pid
	revised.ProposalID = pid2
	apply(revised, "counsellor", false)
	release := fabricmodel.Command{Action: "CASE_REFERRED", CaseID: cid, Hash: fabricmodel.Hash([]byte("changed approved content"))}
	apply(release, "counsellor", false)
	revoke := fabricmodel.Command{Action: "REFERRAL_CONSENT_REVOKED", CaseID: cid, ProposalID: pid}
	apply(revoke, "student", true)
	apply(revised, "counsellor", true)
	apply(approval, "student", false)
	release.Hash = h
	apply(release, "counsellor", false)
	approval.ProposalID = pid2
	apply(approval, "student", true)
	apply(release, "authority", false)
	apply(release, "counsellor", true)
	revoke.ProposalID = pid2
	apply(revoke, "student", false)
	// Two real endorsed transactions against the same state cannot both commit.
	before := s
	success := 0
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			command := fabricmodel.Command{Dataset: before.Dataset, ExpectedVersion: before.Version, SnapshotHash: fabricmodel.Hash([]byte(randomID("concurrent"))), Action: "CASE_NOTE_ADDED", CaseID: cid, NoteID: randomID("note_"), Hash: h}
			if _, err := c.Commit(command, "counsellor"); err == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if success != 1 {
		t.Fatalf("MVCC commit successes: %d", success)
	}
	events, err := c.History(s.Dataset)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) < 8 {
		t.Fatal("Fabric history incomplete")
	}
	for _, event := range events {
		r, err := c.Receipt(event.TxID)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Valid || r.Adapter != "hyperledger-fabric" || len(r.BlockHash) != 64 || len(r.Endorsers) < 2 {
			t.Fatal("missing real commit/endorsement proof")
		}
	}
	t.Logf("Verified %d actual Fabric transactions and block/endorsement proofs across three peers", len(events))
}

func TestRealFabricLegacyProposalReissue(t *testing.T) {
	config := os.Getenv("CRYPTOCARE_FABRIC_CONFIG")
	if config == "" {
		t.Skip("requires real Fabric")
	}
	client, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	s := fabricmodel.Empty(fabricmodel.Hash([]byte(randomID("legacy"))))
	s.SnapshotHash = fabricmodel.Hash([]byte("legacy snapshot"))
	cid, rid, pid := randomID("case_"), randomID("request_"), randomID("proposal_")
	h := fabricmodel.Hash([]byte("legacy encrypted record"))
	s.Cases[cid] = fabricmodel.Case{Hash: h, Student: fabricmodel.AccountRef("student"), Counsellor: fabricmodel.AccountRef("counsellor")}
	s.Requests[rid] = fabricmodel.Request{Hash: h, Student: fabricmodel.AccountRef("student"), Counsellor: fabricmodel.AccountRef("counsellor")}
	s.Proposals[pid] = fabricmodel.Proposal{CaseID: cid, RequestID: rid, Hash: h}
	s.Current[cid] = pid
	s.Approvals[cid] = fabricmodel.Approval{ProposalID: pid, Hash: h}
	s, err = client.Initialize(s)
	if err != nil {
		t.Fatal(err)
	}
	submit := func(c fabricmodel.Command, account string, want bool) {
		t.Helper()
		c.Dataset = s.Dataset
		c.ExpectedVersion = s.Version
		c.SnapshotHash = fabricmodel.Hash([]byte(randomID("snapshot")))
		next, err := client.Commit(c, account)
		if (err == nil) != want {
			t.Fatalf("%s success=%v expected=%v", c.Action, err == nil, want)
		}
		if want {
			s = next
		}
	}
	submit(fabricmodel.Command{Action: "CASE_REFERRED", CaseID: cid, Hash: h}, "counsellor", false)
	submit(fabricmodel.Command{Action: "REFERRAL_CONSENT_GRANTED", CaseID: cid, ProposalID: pid, Hash: h}, "student", false)
	fresh := randomID("proposal_")
	draft := fabricmodel.Command{Action: "REFERRAL_CONSENT_REQUESTED", CaseID: cid, ProposalID: fresh, Replaces: pid, Hash: h}
	submit(draft, "counsellor", false)
	submit(fabricmodel.Command{Action: "REFERRAL_CONSENT_REVOKED", CaseID: cid, ProposalID: pid}, "student", true)
	submit(draft, "counsellor", true)
	submit(fabricmodel.Command{Action: "CASE_REFERRED", CaseID: cid, Hash: h}, "counsellor", false)
	submit(fabricmodel.Command{Action: "REFERRAL_CONSENT_GRANTED", CaseID: cid, ProposalID: fresh, Hash: h}, "student", true)
	submit(fabricmodel.Command{Action: "CASE_REFERRED", CaseID: cid, Hash: h}, "counsellor", true)
	if len(s.Proposals) != 2 || s.Proposals[pid].RequestID != rid || s.Referrals[cid] != h {
		t.Fatal("history/reissue not preserved")
	}
}
