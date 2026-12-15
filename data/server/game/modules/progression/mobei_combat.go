package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) mobeiRefresh(s *message.Session, world string) error {
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return err
	}
	if actor.ID != s.RoleID || actor.Account != s.Account || gameplay.Get(actor, gameplay.Key(2004, 5035)) == 0 {
		return nil
	}
	initWorld := func() *storage.Role {
		return &storage.Role{ID: 9000000000261, Account: world, Attributes: map[string]any{}}
	}
	shared, err := m.Context.Store.LoadOrCreate(world, initWorld)
	if err != nil {
		return err
	}
	needed, err := m.Context.Engine.MobeiNeedsRefresh(shared, actor)
	if err != nil || !needed {
		return err
	}
	_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID || r.Account != s.Account {
			return gameplay.Deny("mobei refresh identity changed")
		}
		return m.Context.Engine.MobeiRefresh(rs[world], r)
	})
	if err == nil {
		m.Context.MarkChanged(s.Account)
	}
	return err
}

func (m *Module) registerMobeiCombat(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	for _, op := range []string{"fight", "fightConfirm", "getFightResultList", "getAwardConfigs", "settleAward"} {
		reg.Register("mobei", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := map[string]any{}
			var err error
			if q.Data != nil {
				args, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid mobei combat arguments")}, nil
				}
			}
			key := ""
			switch op {
			case "fight":
				key = "slotTid"
			case "fightConfirm":
				key = "action"
			case "getFightResultList":
				key = "playerId"
			}
			var value int64
			if key != "" {
				var ok bool
				value, ok = message.Integer(args[key])
				if !ok || value <= 0 || len(args) != 1 || (op == "fightConfirm" && value != 1 && value != 2) {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid mobei combat target")}, nil
				}
			} else if len(args) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected mobei combat argument")}, nil
			}
			data, v, dt, err := m.mobeiRun(s, world, unions, initial, op, value)
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
			if op == "fight" || op == "fightConfirm" {
				result.BeforeResponse = s.MobeiDiff(v)
			}
			return result, nil
		})
	}
}
func (m *Module) mobeiRank(s *message.Session, q proto.Request, obj map[string]any, world, unions string, initial func() *storage.Role) (message.Result, error) {
	tid, a := message.Integer(obj["tid"])
	count, b := message.Integer(obj["count"])
	local, c := obj["local"].(bool)
	if !a || !b || !c || !local || count < 1 || count > 200 || len(obj) != 3 {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid mobei rank scope")}, nil
	}
	op := "rank500"
	if tid == 501 {
		op = "rank501"
	}
	data, _, dt, err := m.mobeiRun(s, world, unions, initial, op, count)
	if err != nil {
		if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
}
