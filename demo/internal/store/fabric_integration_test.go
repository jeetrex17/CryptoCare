package store

import (
	"cryptocare-demo/internal/fabricledger"
	"cryptocare-demo/internal/fabricmodel"
	"os"
	"path/filepath"
	"testing"
)

func TestRealFabricPreparedRecoveryAndTamperRefusal(t *testing.T) {
	config := os.Getenv("CRYPTOCARE_FABRIC_CONFIG")
	if config == "" {
		t.Skip("requires real Fabric network")
	}
	client, err := fabricledger.Open(config)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	path := filepath.Join(t.TempDir(), "db.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.BindKeyVault("test-vault-binding"); err != nil {
		t.Fatal(err)
	}
	const cid = "case_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	env := "opaque encrypted case fixture"
	hash := fabricmodel.Hash([]byte(env))
	if _, err = s.CreateCase(cid, env, "counsellor", hash, "student", "counsellor"); err != nil {
		t.Fatal(err)
	}
	if err = s.AttachFabric(client, false); err == nil {
		t.Fatal("populated data silently migrated")
	}
	if err = s.AttachFabric(client, true); err != nil {
		t.Fatal(err)
	}
	events, receipts, err := s.FabricHistory()
	if err != nil || len(events) != 1 || events[0].Action != "MIGRATION_CHECKPOINT" || !receipts[0].Valid {
		t.Fatalf("checkpoint not real Fabric: %v", err)
	}
	before, _ := os.ReadFile(path)
	note := "opaque encrypted meeting fixture"
	if _, err = s.AddNote(cid, "note_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", note, "counsellor", fabricmodel.Hash([]byte(note))); err != nil {
		t.Fatal(err)
	}
	committed, _ := os.ReadFile(path)
	// Simulate a crash after Fabric commit, before installing the staged cache.
	if err = os.WriteFile(path+".fabric-pending.json", committed, 0o600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, before, 0o600)
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = reopened.AttachFabric(client, false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(committed) {
		t.Fatal("prepared committed snapshot was not recovered")
	}
	if len(reopened.NotesByCase(cid)) != 1 {
		t.Fatal("recovery lost note")
	}
	if _, err = os.Stat(path + ".fabric-pending.json"); !os.IsNotExist(err) {
		t.Fatal("completed preparation not retired")
	}
	// A preparation that never committed cannot replace the actual committed cache.
	other := reopened.data.clone()
	other.Notes = nil
	b, _ := snapshotBytes(other)
	os.WriteFile(path+".fabric-pending.json", b, 0o600)
	if err = reopened.CheckLedger(); err != nil {
		t.Fatal(err)
	}
	if len(reopened.NotesByCase(cid)) != 1 {
		t.Fatal("uncommitted preparation replaced data")
	}
	// Content alteration cannot become authoritative merely by editing JSON.
	corrupted := reopened.data.clone()
	corrupted.Case.EnvelopeJSON = "tampered encrypted fixture"
	b, _ = snapshotBytes(corrupted)
	os.WriteFile(path, b, 0o600)
	if err = reopened.CheckLedger(); err == nil {
		t.Fatal("active store accepted persisted cache tampering")
	}
	tampered, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = tampered.AttachFabric(client, false); err == nil {
		t.Fatal("tampered off-chain cache accepted")
	}
	os.WriteFile(path, committed, 0o600)
	t.Log("Real checkpoint, prepared commit recovery, no uncommitted roll-forward and off-chain tamper refusal verified")
}
