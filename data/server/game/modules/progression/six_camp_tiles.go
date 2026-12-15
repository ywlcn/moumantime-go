package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSixCampTiles(reg *message.Registry, world string) {
	for _, op := range []string{"getTileInfo", "getTileDetail", "tileTeamCount"} {
		reg.Register("sixCamp", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if sixCampVariantRequestID(q) > 0 {
				return m.sixCampVariantRequest(world, s, q)
			}
			field := "tileTid"
			if op == "tileTeamCount" {
				field = "tileList"
			}
			obj, err := egyptRequest(q, "activityId", field)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid six camp tile fields")}, nil
			}
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok || (activity != 812 && activity != 815) {
				return bad()
			}
			args := gameconfig.Row{"activityId": activity}
			if field == "tileList" {
				ids, er := integers(obj[field])
				if er != nil || len(ids) == 0 || len(ids) > 500 {
					return bad()
				}
				raw := []any{}
				for _, id := range ids {
					if id <= 0 {
						return bad()
					}
					raw = append(raw, id)
				}
				args[field] = raw
			} else {
				n, ok := message.Integer(obj[field])
				if !ok || n <= 0 {
					return bad()
				}
				args[field] = n
			}
			if activity == 815 {
				return m.sixCampPeakTileRequest(world, s, q, op, args)
			}
			maker := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			shared, err := m.Context.Store.LoadOrCreate(world, maker)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := m.Context.Engine.SixCampTileAccounts(shared, s.RoleID)
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			makers := map[string]func() *storage.Role{world: maker, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, account := range accounts {
				if account != world {
					makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
			}
			var data any
			changedAccounts := map[string]bool{}
			roles, err := m.sixCampWorldTransaction(world, s.Account, true, makers, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("six camp role ownership mismatch")
				}
				current, er := m.Context.Engine.SixCampTileAccounts(rs[world], s.RoleID)
				if er != nil {
					return er
				}
				for _, account := range current {
					if rs[account] == nil {
						return gameplay.Deny("six camp group membership changed; retry query")
					}
				}
				players := []*storage.Role{}
				for account, r := range rs {
					if account != world && account != s.Account {
						players = append(players, r)
					}
				}
				before := map[string][]int64{}
				for account, r := range rs {
					if account != world {
						for _, kind := range m.Context.Engine.Config.Tables["SoldierType"] {
							before[account] = append(before[account], gameplay.Get(r, gameplay.Key(37147, kind.N("tid"))), gameplay.Get(r, gameplay.Key(44147, kind.N("tid"))))
						}
					}
				}
				data, er = m.Context.Engine.SixCampTileQuery(rs[world], actor, players, op, args)
				if er == nil {
					for account, old := range before {
						for index, kind := range m.Context.Engine.Config.Tables["SoldierType"] {
							r := rs[account]
							if old[index*2] != gameplay.Get(r, gameplay.Key(37147, kind.N("tid"))) || old[index*2+1] != gameplay.Get(r, gameplay.Key(44147, kind.N("tid"))) {
								changedAccounts[account] = true
							}
						}
					}
				}
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			for account := range changedAccounts {
				m.Context.MarkChanged(account)
				if err = m.sixCampQueueMarches(roles[world], roles[account], world); err != nil {
					return message.Result{}, err
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
		})
	}
}
