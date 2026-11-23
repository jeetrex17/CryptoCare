package httpsvc

import (
	"cryptocare-demo/internal/fabricmodel"
	"fmt"
	"os"
	"testing"
)

func TestPresentationRegistry(t *testing.T) {
	if os.Getenv("CRYPTOCARE_PRESENTATION") != "1" {
		t.Skip("presentation mode only")
	}
	if len(students) != 12 {
		t.Fatalf("want 12 students, got %d", len(students))
	}
	counts := map[string]int{}
	seen := map[string]bool{}
	for i, st := range students {
		if seen[st.ID] {
			t.Fatal("duplicate student")
		}
		seen[st.ID] = true
		c := assignedTo(st.ID)
		counts[c]++
		if fabricmodel.Assigned(fabricmodel.AccountRef(st.ID)) != fabricmodel.AccountRef(c) {
			t.Fatalf("assignment differs between API and chaincode: %s", st.ID)
		}
		want := fmt.Sprintf("demo-student-%02d", i+1)
		found := false
		for _, cred := range demoCredential {
			if cred.username == st.ID && cred.password == want && cred.role == "student" {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing credential: %s", st.ID)
		}
	}
	if len(counts) != 4 {
		t.Fatalf("want 4 counsellors, got %v", counts)
	}
	for c, n := range counts {
		if n != 3 {
			t.Fatalf("%s has %d students", c, n)
		}
		if accountProfile(c, "counsellor")["name"] == c {
			t.Fatal("missing counsellor name")
		}
	}
}
