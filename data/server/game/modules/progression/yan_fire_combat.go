package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) yanFireCurrentPushes(shared *storage.Role, s *message.Session, before gameplay.YanFireBattleVersion) ([]proto.Push, error) {
	accounts, base, err := gameplay.YanFireBattleRecipients(shared)
	if err != nil {
		return nil, err
	}
	after, err := gameplay.YanFireBattleRevision(shared)
	if err != nil {
		return nil, err
	}
	out := []proto.Push{}
	if base == nil {
		return out, nil
	}
	for _, code := range []int{2292001, 2292005, 2292003} {
		if code == 2292001 && after.Sequence == before.Sequence || code == 2292005 && after.States == before.States || code == 2292003 && after.Teams == before.Teams {
			continue
		}
		since := before.Sequence
		if after.Sequence < since {
			since = 0
		}
		notice := &gameplay.YanFireBattleNotice{World: base.World, Period: base.Period, Code: code, Since: since}
		op, data, err := notice.Refresh(shared)
		if err != nil {
			return nil, err
		}
		if op == 0 {
			continue
		}
		out = append(out, proto.Push{Sequence: -3, OpCode: op, Data: data})
		for _, account := range accounts {
			if account != s.Account {
				m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: op, Data: notice})
			}
		}
	}
	return out, nil
}
func (m *Module) registerYanFireCombat(reg *message.Registry) {
	m.registerYanFireCombatWorld(reg, unionAccount)
}
func (m *Module) registerYanFireCombatWorld(reg *message.Registry, world string) {
	for _, op := range []string{"getTileDetail", "fight", "fightSpeedUp", "getSelfReport", "getCityReport", "woundedSummon"} {
		reg.Register("yanFire", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid yan fire combat arguments")}, nil
			}
			integer := func(v any) (int64, bool) { n, ok := message.Integer(v); return n, ok && n > 0 && n <= 9007199254740991 }
			var id, tile, use int64
			var ok bool
			if op == "getSelfReport" || op == "getCityReport" || op == "woundedSummon" {
				id, ok = integer(q.Data)
				if !ok {
					return bad()
				}
			} else {
				obj, err := message.Object(q.Data)
				if err != nil {
					return bad()
				}
				n := 2
				if op == "fightSpeedUp" {
					n = 3
					use, ok = integer(obj["useCnt"])
					if !ok || use > 100 {
						return bad()
					}
				}
				if len(obj) != n {
					return bad()
				}
				id, ok = integer(obj["activityId"])
				if !ok {
					return bad()
				}
				tile, ok = integer(obj["tileTid"])
				if !ok {
					return bad()
				}
			}
			if id != gameplay.YanFireActivityID {
				return bad()
			}
			var data any
			var before gameplay.YanFireBattleVersion
			roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				before, err = gameplay.YanFireBattleRevision(roles[world])
				if err != nil {
					return err
				}
				data, err = m.Context.Engine.YanFireCombatCommand(roles[world], actor, op, id, tile, use)
				if err != nil {
					return err
				}
				return m.Context.Engine.Sync(actor)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			changed, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			pushes, err := m.yanFireCurrentPushes(roles[world], s, before)
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
