package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTeamWestLandMonsterQuery(reg *message.Registry) {
	reg.Register("teamWestLand", "queryPointMonster", func(s *message.Session, q proto.Request) (message.Result, error) {
		refuse := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 3 || !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
			return refuse("invalid teamWestLand monster query")
		}
		args := gameconfig.Row{}
		for _, key := range []string{"activityId", "chapterId", "pointId"} {
			n, ok := message.Integer(obj[key])
			if !ok || n <= 0 || n > 9007199254740991 {
				return refuse("invalid teamWestLand query identifier")
			}
			args[key] = n
		}
		if args.N("activityId") != gameplay.TeamWestLandActivityID {
			return refuse("wrong teamWestLand activity")
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		server := gameplay.Get(actor, 1061)
		if actor.ID != s.RoleID || actor.Account != s.Account || server <= 0 {
			return refuse("teamWestLand query role mismatch")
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
			data, err = m.Context.Engine.TeamWestLandQueryPointMonster(world, actor, rules, args)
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
