package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerChaosJourneyCityRoster(reg *message.Registry, world string) {
	for _, op := range []string{"cityWarGroupInfo", "cityWarDefense"} {
		op := op
		reg.Register("chaosJourney", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chaos roster request")}, nil
			}
			defense := op == "cityWarDefense"
			fields := []string{"activityId", "tier", "groupId"}
			if defense {
				fields = []string{"activityId", "cityWarEnergy"}
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok {
				return bad()
			}
			tier, group := int64(1), int64(0)
			if defense {
				energy, ok := message.Integer(obj["cityWarEnergy"])
				if !ok || energy != 0 {
					return bad()
				}
			} else {
				tier, ok = message.Integer(obj["tier"])
				if !ok {
					return bad()
				}
				group, ok = message.Integer(obj["groupId"])
				if !ok {
					return bad()
				}
			}
			initWorld := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			initial := map[string]func() *storage.Role{world: initWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			retry := errors.New("chaos roster changed")
			for attempt := 0; attempt < 16; attempt++ {
				var accounts []string
				_, err = m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("chaos role mismatch")
					}
					var er error
					accounts, er = m.Context.Engine.ChaosCityRosterAccounts(rs[world], rs[s.Account], activity, tier, group, defense)
					return er
				})
				if err != nil {
					if gameplay.IsRefusal(err) {
						return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
					}
					return message.Result{}, err
				}
				makers := map[string]func() *storage.Role{}
				for a, f := range initial {
					makers[a] = f
				}
				for _, a := range accounts {
					if _, exists := makers[a]; !exists {
						makers[a] = func() *storage.Role { return &storage.Role{Account: a, Attributes: map[string]any{}} }
					}
				}
				var out any
				_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("chaos role mismatch")
					}
					current, er := m.Context.Engine.ChaosCityRosterAccounts(rs[world], rs[s.Account], activity, tier, group, defense)
					if er != nil {
						return er
					}
					for _, a := range current {
						if rs[a] == nil {
							return retry
						}
					}
					out, er = m.Context.Engine.ChaosCityRosterView(rs[world], rs[s.Account], rs, activity, tier, group, defense)
					return er
				})
				if errors.Is(err, retry) {
					continue
				}
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				if err != nil {
					return message.Result{}, err
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "chaos membership changed; retry")}, nil
		})
	}
}
