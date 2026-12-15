package message

import "shiguang/proto"

// This is a connection-owned page subscription, not guild membership or combat
// eligibility. A fresh connection begins outside the page automatically.
func chaosCityPageCompleted(s *Session, q proto.Request) {
	if q.Module == "user" && (q.Operation == "login" || q.Operation == "logout") {
		s.ChaosCityPageRole = 0
		s.ChaosCityPageAccount = ""
		return
	}
	if q.Module != "chaosJourney" {
		return
	}
	obj, _ := Object(q.Data)
	id, _ := Integer(obj["activityId"])
	if id != 818 {
		return
	}
	if q.Operation == "cityWarInfo" {
		s.ChaosCityPageRole = s.RoleID
		s.ChaosCityPageAccount = s.Account
	}
	if q.Operation == "cityWarLeave" {
		s.ChaosCityPageRole = 0
		s.ChaosCityPageAccount = ""
	}
}
