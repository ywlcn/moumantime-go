package progression

import (
	"shiguang/game/message"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCityLeave(reg *message.Registry) {
	reg.Register("chaosJourney", "cityWarLeave", func(s *message.Session, q proto.Request) (message.Result, error) {
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "chaos city page is not entered")}, nil
		}
		obj, err := egyptRequest(q, "activityId")
		if err != nil {
			return bad()
		}
		id, ok := message.Integer(obj["activityId"])
		if !ok || id != 818 || s.RoleID <= 0 || s.ChaosCityPageRole != s.RoleID || s.ChaosCityPageAccount != s.Account {
			return bad()
		}
		// The registry completion hook clears the actual connection page state only
		// after handler success. No resource, qualification or battle reset.
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"left": true}}}, nil
	})
}
