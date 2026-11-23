package httpsvc

import (
	"context"
	"cryptocare-demo/internal/enrollment"
	"cryptocare-demo/internal/store"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
)

type accountContextKey struct{}

func accountID(r *http.Request) string {
	id, _ := r.Context().Value(accountContextKey{}).(string)
	return id
}

// Synthetic enrollment registry. Assignment is server controlled, never a request field.
type studentAccount struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	StudentNumber string `json:"student_number"`
}

var students = []studentAccount{{"student", "Maya Raman", "STU-1042"}, {"student-2", "Arjun Shah", "STU-1043"}, {"student-3", "Leena Rao", "STU-1044"}}

func init() {
	if os.Getenv("CRYPTOCARE_PRESENTATION") != "1" {
		return
	}
	for _, st := range enrollment.Students {
		students = append(students, studentAccount{st.ID, st.Name, st.Number})
	}
	for _, st := range enrollment.Students {
		demoCredential = append(demoCredential, struct{ username, password, role string }{st.ID, fmt.Sprintf("demo-student-%02d", st.User-5), "student"})
	}
	for _, c := range enrollment.Counsellors {
		demoCredential = append(demoCredential, struct{ username, password, role string }{c.ID, fmt.Sprintf("demo-counsellor-%02d", c.User-4), "counsellor"})
	}
}
func assignedTo(id string) string {
	if os.Getenv("CRYPTOCARE_PRESENTATION") == "1" {
		for _, st := range enrollment.Students {
			if st.ID == id {
				return st.Counsellor
			}
		}
	}

	switch id {
	case "student", "student-2":
		return "counsellor"
	case "student-3":
		return "counsellor-2"
	}
	return ""
}
func (s *Service) allowed(c store.CaseRecord, r *http.Request, role string) bool {
	id := accountID(r)
	return role == "student" && c.StudentID == id || role == "counsellor" && c.CounsellorID == id && assignedTo(c.StudentID) == id
}
func (s *Service) visibleCases(r *http.Request, role string) []store.CaseRecord {
	cs, _, _, _ := s.st.AllSnapshot()
	out := []store.CaseRecord{}
	for _, c := range cs {
		if s.allowed(c, r, role) || role == "authority" && s.st.HasReferralFor(c.CaseID) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CaseID < out[j].CaseID })
	return out
}
func (s *Service) selectedCase(r *http.Request, role string) (store.CaseRecord, bool) {
	id := r.URL.Query().Get("case_id")
	cs := s.visibleCases(r, role)
	if id == "" && len(cs) == 1 {
		return cs[0], true
	}
	for _, c := range cs {
		if c.CaseID == id {
			return c, true
		}
	}
	return store.CaseRecord{}, false
}
func (s *Service) ownsCase(w http.ResponseWriter, r *http.Request, role, id string) bool {
	c, err := s.st.GetCase(id)
	if err != nil || !s.allowed(c, r, role) {
		writeErr(w, 404, "no matching case")
		return false
	}
	return true
}
func (s *Service) studentDirectory(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != "GET" {
		writeErr(w, 405, "GET only")
		return
	}
	if role != "counsellor" {
		writeErr(w, 403, "counsellor only")
		return
	}
	cs, _, _, _ := s.st.AllSnapshot()
	out := []studentAccount{}
	for _, st := range students {
		if assignedTo(st.ID) != accountID(r) {
			continue
		}
		exists := false
		for _, c := range cs {
			if c.StudentID == st.ID {
				exists = true
			}
		}
		if !exists {
			out = append(out, st)
		}
	}
	writeJSON(w, 200, map[string]any{"students": out})
}
func withAccount(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), accountContextKey{}, id))
}

func (s *Service) referralPreview(w http.ResponseWriter, r *http.Request, role string) {
	if r.Method != "GET" {
		writeErr(w, 405, "GET only")
		return
	}
	if role != "counsellor" {
		writeErr(w, 403, "counsellor only")
		return
	}
	c, ok := s.selectedCase(r, role)
	if !ok {
		writeErr(w, 404, "no matching case")
		return
	}
	if !s.targetedForCase(c) {
		writeErr(w, 409, "a counsellor-initiated proposal is required")
		return
	}
	env := s.st.ApprovedReferral(c.CaseID)
	if !s.st.Consent(c.CaseID) || env == "" {
		writeErr(w, 404, "no approved referral")
		return
	}
	writeJSON(w, 200, map[string]any{"envelope": json.RawMessage(env)})
}
