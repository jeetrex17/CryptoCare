package httpsvc

import (
	"cryptocare-demo/internal/fabricmodel"
	"cryptocare-demo/internal/store"
	"encoding/json"
	"strings"
	"testing"
)

func TestDemoCaseLabels(t *testing.T) {
	t.Setenv("CRYPTOCARE_PRESENTATION", "1")
	events := []fabricmodel.Event{{CaseID: "alpha"}, {CaseID: "historical"}, {CaseID: "beta"}, {CaseID: "alpha"}, {CaseID: "unknown"}, {CaseID: "wrong-assignment"}, {}}
	cases := []store.CaseRecord{
		{CaseID: "alpha", StudentID: "student-4", CounsellorID: "counsellor"},
		{CaseID: "beta", StudentID: "student", CounsellorID: "counsellor"},
		{CaseID: "unknown", StudentID: "outside-fixtures", CounsellorID: "counsellor"},
		{CaseID: "wrong-assignment", StudentID: "student", CounsellorID: "counsellor-4"},
	}
	labels := demoCaseLabels(events, cases)
	if len(labels) != 2 || labels["alpha"] != "Demo case 01" || labels["beta"] != "Demo case 02" {
		t.Fatalf("unexpected demo labels: %v", labels)
	}
	for _, event := range events {
		data, err := json.Marshal(fabricPublicEvent{DemoCase: labels[event.CaseID]})
		if err != nil || (event.CaseID != "" && strings.Contains(string(data), event.CaseID)) {
			t.Fatalf("public payload leaked case ID: %s (%v)", data, err)
		}
		if (labels[event.CaseID] != "") != strings.Contains(string(data), "\"demo_case\"") {
			t.Fatalf("unexpected public case label: %s", data)
		}
	}
	data, err := json.Marshal(fabricPublicEvent{})
	if err != nil || strings.Contains(string(data), "\"demo_case\"") {
		t.Fatalf("normal public payload should omit demo label: %s (%v)", data, err)
	}
}
