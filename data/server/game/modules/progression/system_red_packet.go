package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) systemPacketPendingResult(s *message.Session, out message.Result, err error, before []gameplay.SystemPacketPending) (message.Result, error) {
	if err != nil || out.Response.Code != nil {
		return out, err
	}
	r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	pending, err := m.Context.Engine.SystemRedPacketPending(r)
	if err != nil {
		return message.Result{}, err
	}
	old := map[string]bool{}
	for _, v := range before {
		old[v.PacketID] = true
	}
	newPending := []gameplay.SystemPacketPending{}
	for _, v := range pending {
		if !old[v.PacketID] {
			newPending = append(newPending, v)
		}
	}
	pending = newPending
	if len(pending) > 0 {
		out.Pushes = append(out.Pushes, proto.Push{Sequence: -3, OpCode: 12350, Data: map[string]any{"pendingList": pending}})
	}
	return out, nil
}
func (m *Module) registerSystemRedPacket(reg *message.Registry, world string) {
	for _, op := range []string{"send", "abandon", "open", "draw"} {
		reg.Register("systemRedPacket", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid system red packet request")}, nil
			}
			fields := []string{"packetId"}
			if op == "send" {
				fields = append(fields, "channel")
			}
			obj, er := egyptRequest(q, fields...)
			if er != nil {
				return bad()
			}
			id, ok := obj["packetId"].(string)
			if !ok || len(id) == 0 || len(id) > 100 {
				return bad()
			}
			channel := int64(0)
			if op == "send" {
				channel, ok = message.Integer(obj["channel"])
				if !ok || (channel != 1 && channel != 2) {
					return bad()
				}
			}
			nonce, stale, er := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if er != nil {
				return message.Result{}, er
			}
			if stale {
				return bad()
			}
			makers := map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			scope := ""
			if op == "send" {
				r, er := m.Context.Store.LoadOrCreate(s.Account, makers[s.Account])
				if er != nil {
					return message.Result{}, er
				}
				scope, er = m.Context.Engine.ChatScope(r, fmt.Sprintf("%d-", channel))
				if er != nil {
					return bad()
				}
				makers[scope] = func() *storage.Role { return gameplay.ChatInitial(scope) }
			}
			var out any
			rs, er := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("role mismatch")
				}
				var er error
				out, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "systemRedPacket."+op, obj, func(r *storage.Role) (any, error) {
					return m.Context.Engine.SystemRedPacket(rs[world], r, rs[scope], op, id, channel)
				})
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
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
		})
	}
}
