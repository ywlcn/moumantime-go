package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) castSwordPacketMove(s *message.Session, q proto.Request, args gameconfig.Row, nonce string) (message.Result, error) {
	r, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if er != nil {
		return message.Result{}, er
	}
	scope, er := m.Context.Engine.ChatScope(r, "3-839")
	if er != nil {
		return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
	}
	noticeScope, er := m.Context.Engine.ChatScope(r, "1005-839")
	if er != nil {
		return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
	}
	makers := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, unionAccount: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: unionAccount, Attributes: map[string]any{}}
	}, scope: func() *storage.Role { return gameplay.ChatInitial(scope) }}
	makers[noticeScope] = func() *storage.Role { return gameplay.ChatInitial(noticeScope) }
	var out, state any
	var conditions []any
	rs, er := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID {
			return gameplay.Deny("sword role mismatch")
		}
		if er := m.Context.Engine.Sync(r); er != nil {
			return er
		}
		observed := map[string]any{}
		for k, v := range r.Attributes {
			observed[k] = v
		}
		var er error
		out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "castSword.move", args, func(clone *storage.Role) (any, error) {
			out, er := m.Context.Engine.CastSword(clone, "move", args)
			if er != nil {
				return nil, er
			}
			if er = m.Context.Engine.PublishCastSwordPackets(rs[unionAccount], clone, rs[scope], rs[noticeScope]); er != nil {
				return nil, er
			}
			return out, nil
		})
		if er != nil {
			return er
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		if er = m.Context.Engine.ObserveActivities(r, observed); er != nil {
			return er
		}
		conditions = m.Context.Engine.ActivityConditions(r)
		state, er = m.Context.Engine.ActivityRedPacketState(rs[unionAccount], r)
		return er
	})
	if gameplay.IsRefusal(er) {
		return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
	}
	if er != nil {
		return message.Result{}, er
	}
	changed, er := rs[s.Account].Snapshot()
	if er != nil {
		return message.Result{}, er
	}
	m.Context.MarkChanged(s.Account)
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 140, Data: state}, {Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": conditions}}}}, nil
}
func (m *Module) registerActivityRedPacket(reg *message.Registry, world string) {
	for _, op := range []string{"open", "draw"} {
		reg.Register("activityRedPacket", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid activity packet request")}, nil
			}
			obj, er := egyptRequest(q, "activityId", "id")
			if er != nil {
				return bad()
			}
			id, ok := message.Integer(obj["activityId"])
			packet, pok := obj["id"].(string)
			if !ok || !pok || len(packet) < 1 || len(packet) > 100 {
				return bad()
			}
			nonce, stale, er := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if er != nil {
				return message.Result{}, er
			}
			if stale {
				return bad()
			}
			var out, state any
			rs, er := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("packet role mismatch")
				}
				var er error
				out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "activityRedPacket."+op, obj, func(clone *storage.Role) (any, error) {
					return m.Context.Engine.ActivityRedPacket(rs[world], clone, id, packet, op == "draw")
				})
				if er != nil {
					return er
				}
				state, er = m.Context.Engine.ActivityRedPacketState(rs[world], r)
				return er
			})
			if gameplay.IsRefusal(er) {
				return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
			}
			if er != nil {
				return message.Result{}, er
			}
			changed, er := rs[s.Account].Snapshot()
			if er != nil {
				return message.Result{}, er
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 140, Data: state}}}, nil
		})
	}
}
