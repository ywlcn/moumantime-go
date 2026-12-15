package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTeamWestLandLogs(reg *message.Registry) {
	reg.Register("teamWestLand", "logList", func(s *message.Session, q proto.Request) (message.Result, error) {
		refuse := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 2 || !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
			return refuse("invalid teamWestLand logs request")
		}
		activity, ok := message.Integer(obj["activityId"])
		limit, valid := message.Integer(obj["limit"])
		if !ok || activity != gameplay.TeamWestLandActivityID || !valid || limit <= 0 || limit > 1000 {
			return refuse("invalid teamWestLand logs parameters")
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		server := gameplay.Get(actor, 1061)
		if actor.ID != s.RoleID || actor.Account != s.Account || server <= 0 {
			return refuse("teamWestLand logs role mismatch")
		}
		account := fmt.Sprintf("\x00system/team-west-land/867/%d", server)
		world, err := m.Context.Store.LoadOrCreate(account, func() *storage.Role {
			return &storage.Role{ID: 9000000000867, Account: account, Attributes: map[string]any{}}
		})
		if err != nil {
			return message.Result{}, err
		}
		rules, err := gameplay.TeamWestLandBoundMarkRules(world)
		var data any
		if err == nil {
			data, err = m.Context.Engine.TeamWestLandLogList(actor, rules, activity, limit)
		}
		if gameplay.IsRefusal(err) {
			return refuse(err.Error())
		}
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
