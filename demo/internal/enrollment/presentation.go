// Package enrollment defines additional fictional presentation accounts.
package enrollment

import "fmt"

type Student struct {
	ID, Name, Number, Counsellor string
	User                         int
}
type Counsellor struct {
	ID, Name string
	User     int
}

var Counsellors = []Counsellor{{"counsellor-3", "Dr. Nisha Kapoor", 7}, {"counsellor-4", "Dr. Vikram Sen", 8}}
var Students = []Student{
	{"student-4", "Aarav Menon", "STU-1045", "counsellor", 9},
	{"student-5", "Isha Patel", "STU-1046", "counsellor-2", 10},
	{"student-6", "Kabir Sethi", "STU-1047", "counsellor-2", 11},
	{"student-7", "Ananya Bose", "STU-1048", "counsellor-3", 12},
	{"student-8", "Rohan Nair", "STU-1049", "counsellor-3", 13},
	{"student-9", "Meera Joshi", "STU-1050", "counsellor-3", 14},
	{"student-10", "Dev Malhotra", "STU-1051", "counsellor-4", 15},
	{"student-11", "Sara Khan", "STU-1052", "counsellor-4", 16},
	{"student-12", "Neel Deshmukh", "STU-1053", "counsellor-4", 17},
}

func CN(user int) string { return fmt.Sprintf("User%d@care.cryptocare.local", user) }
