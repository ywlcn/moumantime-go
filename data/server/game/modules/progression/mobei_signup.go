package progression

import (
	"encoding/json"
	"errors"
	"reflect"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const mobeiWorldAccount = "\x00system/mobei-signup"

func (m *Module) registerMobeiSignup(reg *message.Registry) {
	m.registerMobeiSignupWorld(reg, mobeiWorldAccount, unionAccount, unionInitial)
}
func (m *Module) mobeiRun(s *message.Session, world, unions string, initial func() *storage.Role, op string, slot int64) (any, gameplay.MobeiSnapshot, []any, error) {
	var data any
	var snap gameplay.MobeiSnapshot
	var dt []any
	changed := []string{}
	for attempt := 0; attempt < 3; attempt++ {
		u, err := m.Context.Store.LoadOrCreate(unions, initial)
		if err != nil {
			return nil, snap, nil, err
		}
		registry, err := gameplay.ReadUnions(u)
		if err != nil {
			return nil, snap, nil, err
		}
		w, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
			return &storage.Role{ID: 9000000000261, Account: world, Attributes: map[string]any{}}
		})
		if err != nil {
			return nil, snap, nil, err
		}
		hint, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return nil, snap, nil, err
		}
		ids, err := m.Context.Engine.MobeiRequiredIDs(w, u, hint, op, slot)
		if err != nil {
			return nil, snap, nil, err
		}
		actual := map[int64]*storage.Role{}
		for start := 0; start < len(ids); start += 100 {
			part, er := m.Context.Store.RolesByID(ids[start:min(start+100, len(ids))])
			if er != nil {
				return nil, snap, nil, er
			}
			for id, r := range part {
				actual[id] = r
			}
		}
		inits := map[string]func() *storage.Role{world: func() *storage.Role {
			return &storage.Role{ID: 9000000000261, Account: world, Attributes: map[string]any{}}
		}, unions: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
		for _, r := range actual {
			account := r.Account
			if _, ok := inits[account]; !ok {
				inits[account] = func() *storage.Role { return &storage.Role{Account: account, Attributes: map[string]any{}} }
			}
		}
		if op == "report" {
			scope, er := m.Context.Engine.ChatScope(hint, "2-")
			if er != nil {
				return nil, snap, nil, er
			}
			inits[scope] = func() *storage.Role { return gameplay.ChatInitial(scope) }
		}
		if len(inits) > 128 {
			return nil, snap, nil, gameplay.Deny("mobei atomic participant capacity exceeded")
		}
		_, err = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			a := rs[s.Account]
			if a.ID != s.RoleID || a.Account != s.Account {
				return gameplay.Deny("mobei role ownership changed")
			}
			locked, er := gameplay.ReadUnions(rs[unions])
			if er != nil {
				return er
			}
			if len(locked.Guilds) != len(registry.Guilds) {
				return gameplay.ErrUnionParticipants
			}
			for id, g := range locked.Guilds {
				before := registry.Guilds[id]
				if (g == nil) != (before == nil) {
					return gameplay.ErrUnionParticipants
				}
				if g != nil && !reflect.DeepEqual(g.Members, before.Members) {
					return gameplay.ErrUnionParticipants
				}
			}
			needed, er := m.Context.Engine.MobeiRequiredIDs(rs[world], rs[unions], a, op, slot)
			if er != nil {
				return er
			}
			hinted := map[int64]bool{}
			for _, id := range ids {
				hinted[id] = true
			}
			for _, id := range needed {
				if !hinted[id] {
					return gameplay.ErrUnionParticipants
				}
				if prev := actual[id]; prev != nil {
					r := rs[prev.Account]
					if r == nil || r.ID != id || r.Account != prev.Account {
						return gameplay.ErrUnionParticipants
					}
				}
			}
			beforeAttrs := map[string][]byte{}
			for account, r := range rs {
				beforeAttrs[account], _ = json.Marshal(r.Attributes)
			}
			data, snap, er = m.Context.Engine.MobeiSignup(rs[world], rs[unions], a, rs, op, slot)
			if er != nil {
				return er
			}
			changed = nil
			for account, r := range rs {
				after, _ := json.Marshal(r.Attributes)
				if string(beforeAttrs[account]) != string(after) {
					changed = append(changed, account)
				}
			}
			dt, er = a.Snapshot()
			return er
		})
		if errors.Is(err, gameplay.ErrUnionParticipants) {
			continue
		}
		if err == nil {
			for _, account := range changed {
				m.Context.MarkChanged(account)
			}
		}
		return data, snap, dt, err
	}
	return nil, snap, nil, gameplay.ErrUnionParticipants
}
func (m *Module) registerMobeiSignupWorld(reg *message.Registry, world, unions string, initial func() *storage.Role) {
	m.registerMobeiCombat(reg, world, unions, initial)
	m.registerMobeiItems(reg, world, unions, initial)
	oldPoll := reg.PollPushes
	reg.PollPushes = func(s *message.Session) ([]proto.Push, error) {
		out := []proto.Push{}
		if oldPoll != nil {
			var err error
			out, err = oldPoll(s)
			if err != nil {
				return nil, err
			}
		}
		if s.MobeiView == nil {
			if s.Authenticated && (s.CheckAuth == nil || s.CheckAuth()) {
				err := m.mobeiRefresh(s, world)
				if err != nil && !gameplay.IsRefusal(err) && !errors.Is(err, gameplay.ErrUnionParticipants) {
					return nil, err
				}
			}
			return out, nil
		}
		if !s.Authenticated || (s.CheckAuth != nil && !s.CheckAuth()) {
			s.MobeiView = nil
			return out, nil
		}
		_, v, _, err := m.mobeiRun(s, world, unions, initial, "poll", 0)
		if errors.Is(err, gameplay.ErrUnionParticipants) {
			return out, nil
		}
		if gameplay.IsRefusal(err) {
			s.MobeiView = nil
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		return append(out, s.MobeiDiff(v)...), nil
	}
	for _, op := range []string{"getGroupInfo", "getBaseData", "getSelfTeam", "enter", "join", "leave", "getUnionList", "getMemberList", "unionBossScore"} {
		reg.Register("mobei", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj := map[string]any{}
			var err error
			var slot int64
			if q.Data != nil {
				obj, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid mobei arguments")}, nil
				}
			}
			if op == "getMemberList" {
				var ok bool
				slot, ok = message.Integer(obj["unionId"])
				if !ok || slot <= 0 || len(obj) != 1 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid mobei union")}, nil
				}
			}
			if op == "join" {
				var ok bool
				slot, ok = message.Integer(obj["slotTid"])
				if !ok || slot <= 0 || len(obj) != 1 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid mobei slot")}, nil
				}
			}
			if op == "getGroupInfo" && len(obj) > 0 {
				v, ok := obj["groupInfo"]
				if !ok || len(obj) != 1 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid group filter")}, nil
				}
				if v != nil {
					g, er := message.Object(v)
					if er != nil || len(g) != 2 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid group")}, nil
					}
					typ, ok := message.Integer(g["groupType"])
					id, yes := message.Integer(g["groupId"])
					slot = id
					if !ok || !yes || typ != 1 || id <= 0 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid group")}, nil
					}
				}
			} else if op != "join" && op != "getMemberList" && len(obj) > 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected mobei arguments")}, nil
			}
			data, v, dt, err := m.mobeiRun(s, world, unions, initial, op, slot)
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
			if op == "enter" {
				m.Context.MarkChanged(s.Account)
				s.MobeiEnter(v)
				result.Response.Changed = dt
			} else if op == "join" || op == "leave" {
				m.Context.MarkChanged(s.Account)
				result.BeforeResponse = s.MobeiDiff(v)
				result.Response.Changed = dt
			}
			return result, nil
		})
	}
}
