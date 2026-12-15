package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFightReplay(reg *message.Registry, worlds ...string) {
	reg.Register("fightReplay", "queryReplay", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 1 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid fight replay request")}, nil
		}
		id, ok := obj["uuid"].(string)
		if !ok || len(id) != 69 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid fight replay id")}, nil
		}
		roles, err := m.Context.Store.RolesByID([]int64{s.RoleID})
		if err != nil {
			return message.Result{}, err
		}
		r := roles[s.RoleID]
		if r == nil || r.Account != s.Account || r.ID != s.RoleID {
			return message.Result{Response: proto.Refuse(q.Sequence, "replay owner unavailable")}, nil
		}
		data, err := m.Context.Engine.FightReplay(r, id)
		if gameplay.IsRefusal(err) {
			world := unionAccount
			if len(worlds) > 0 {
				world = worlds[0]
			}
			shared, er := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			})
			if er != nil {
				return message.Result{}, er
			}
			data, err = m.Context.Engine.SkyBattleCombatReplay(shared, r, id)
		}
		if gameplay.IsRefusal(err) {
			world := mobeiWorldAccount
			unionWorld := unionAccount
			if len(worlds) > 0 {
				unionWorld = worlds[0]
			}
			if len(worlds) > 1 {
				world = worlds[1]
			}
			_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000261, Attributes: map[string]any{}}
			}, unionWorld: func() *storage.Role { r := unionInitial(); r.Account = unionWorld; return r }, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID || actor.Account != s.Account {
					return gameplay.Deny("mobei replay identity changed")
				}
				var er error
				data, er = m.Context.Engine.MobeiReplay(rs[world], rs[unionWorld], actor, id)
				return er
			})
		}
		if gameplay.IsRefusal(err) {
			world := fmt.Sprintf("\x00system/budo/864/%d", gameplay.Get(r, 1061))
			shared, er := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
				return &storage.Role{ID: 9000000000864, Account: world}
			})
			if er != nil {
				return message.Result{}, er
			}
			data, err = m.Context.Engine.BudoLocalReplay(shared, r, id)
		}
		if gameplay.IsRefusal(err) {
			world := fmt.Sprintf("\x00system/five-hill/863/%d", gameplay.Get(r, 1061))
			shared, er := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
				return &storage.Role{ID: 9000000000863, Account: world}
			})
			if er != nil {
				return message.Result{}, er
			}
			data, err = m.Context.Engine.FiveHillLocalReplay(shared, r, id)
		}
		if err != nil {
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
	})
}
