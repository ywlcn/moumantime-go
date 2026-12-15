package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) joyLifePowerRequest(s *message.Session, q proto.Request, world string, worship bool, partition int64) (message.Result, error) {
	initialWorld := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	committed, err := m.Context.Store.LoadOrCreate(world, initialWorld)
	if err != nil {
		return message.Result{}, err
	}
	needed, err := m.Context.Engine.JoyLifePowerNeedsRoster(committed, actor)
	if err != nil {
		return message.Result{}, err
	}
	var roles []*storage.Role
	if needed {
		roles, err = m.Context.Store.RankingFactParticipants(gameplay.Get(actor, 1061), m.Context.Engine.RankingActivityPeriod(), []string{"joy-life:practice:v1"})
		if err != nil {
			return message.Result{}, err
		}
	}
	var out any
	rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{
		world: func() *storage.Role {
			return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
		},
		s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
	}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("joy life worship role mismatch")
		}
		if !needed {
			stillNeeds, er := m.Context.Engine.JoyLifePowerNeedsRoster(rs[world], rs[s.Account])
			if er != nil {
				return er
			}
			if stillNeeds {
				return gameplay.Deny("joy life settlement changed; retry")
			}
		}
		var er error
		if worship {
			out, er = m.Context.Engine.JoyLifeWorship(rs[world], rs[s.Account], roles, 814)
		} else {
			out, er = m.Context.Engine.JoyLifePowerRank(rs[world], rs[s.Account], roles, 1201, partition)
		}
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	changed, err := rs[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
}
func (m *Module) registerJoyLifeWorship(reg *message.Registry, world string) {
	reg.Register("joyLife", "worship", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "activityId")
		id, ok := message.Integer(obj["activityId"])
		if err != nil || !ok || id != 814 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life worship request")}, nil
		}
		return m.joyLifePowerRequest(s, q, world, true, 0)
	})
}
