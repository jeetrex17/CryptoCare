package fabricmodel

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPolicyIdentityAndStateValidation(t *testing.T) {
	for _, a := range Accounts {
		who, err := Identity(a.MSP, a.CN)
		if err != nil || who.Ref != AccountRef(a.Name) || who.Role != a.Role {
			t.Fatal("fixture certificate mapping mismatch", a.Name)
		}
	}
	for _, pair := range [][2]string{{"CareMSP", "User1@administration.cryptocare.local"}, {"AdministrationMSP", "User3@care.cryptocare.local"}, {"CareMSP", "unknown"}} {
		if _, err := Identity(pair[0], pair[1]); err == nil {
			t.Fatal("unregistered identity accepted")
		}
	}
	s := Empty(Hash([]byte("unit dataset")))
	s.SnapshotHash = Hash([]byte("initial"))
	s.Cases["case_"+strings.Repeat("a", 32)] = Case{Hash: Hash([]byte("ciphertext"))}
	if err := Validate(s); err == nil {
		t.Fatal("empty ownership accepted")
	}
}
func TestRejectedTransitionDoesNotMutatePriorState(t *testing.T) {
	s := Empty(Hash([]byte("dataset")))
	s.SnapshotHash = Hash([]byte("initial"))
	s.Version = 1
	original, _ := json.Marshal(s)
	command := Command{Dataset: s.Dataset, ExpectedVersion: 1, SnapshotHash: Hash([]byte("next")), Action: "CASE_CREATED", CaseID: "case_" + strings.Repeat("b", 32), Student: AccountRef("student"), Counsellor: AccountRef("counsellor"), Hash: Hash([]byte("cipher"))}
	if _, err := Apply(s, command, Actor{Ref: AccountRef("authority"), Role: "authority"}); err == nil {
		t.Fatal("wrong-role case creation accepted")
	}
	after, _ := json.Marshal(s)
	if string(original) != string(after) {
		t.Fatal("rejection mutated input state")
	}
	good, err := Apply(s, command, Actor{Ref: AccountRef("counsellor"), Role: "counsellor"})
	if err != nil {
		t.Fatal(err)
	}
	if good.Version != 2 || good.Event.Action != "CASE_CREATED" {
		t.Fatal("missing ledger version/event")
	}
	command.SnapshotHash = Hash([]byte("stale"))
	if _, err = Apply(good, command, Actor{Ref: AccountRef("counsellor"), Role: "counsellor"}); err == nil {
		t.Fatal("stale ledger version accepted")
	}
}
