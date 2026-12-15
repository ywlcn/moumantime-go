package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) skyBattleChatRead(s *message.Session, wire string, after int64, world string) ([]gameplay.ChatMessage, int64, string, error) {
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return nil, 0, "", err
	}
	scope, err := m.Context.Engine.SkyBattleChatScopeName(actor, wire)
	if err != nil {
		return nil, 0, "", err
	}
	makers := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, scope: func() *storage.Role { return gameplay.ChatInitial(scope) }}
	var list []gameplay.ChatMessage
	var last int64
	_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID {
			return gameplay.Deny("sky chat role mismatch")
		}
		actual, er := m.Context.Engine.SkyBattleChatScope(rs[world], r, wire)
		if er != nil {
			return er
		}
		if actual != scope {
			return gameplay.Deny("sky chat scope changed")
		}
		list, last, er = gameplay.ChatRead(rs[scope], after)
		if er != nil {
			return er
		}
		list, er = gameplay.ChatFilter(r, list)
		return er
	})
	return list, last, scope, err
}
func (m *Module) skyBattleChat(s *message.Session, q proto.Request, op string, obj map[string]any, wire, world string) (message.Result, error) {
	fail := func(err error) (message.Result, error) {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	if s.ChatRooms == nil {
		s.ChatRooms = map[string]message.ChatCursor{}
	}
	if _, ok := s.ChatRooms[wire]; !ok && len(s.ChatRooms) >= 8 {
		return fail(gameplay.Deny("too many chat subscriptions"))
	}
	if op == "pull" {
		list, last, scope, err := m.skyBattleChatRead(s, wire, 0, world)
		if err != nil {
			return fail(err)
		}
		s.ChatRooms[wire] = message.ChatCursor{Scope: scope, After: last}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"msgList": list}}}, nil
	}
	content, ok := obj["content"].(string)
	kind, valid := message.Integer(obj["contentType"])
	if !ok || !valid {
		return fail(gameplay.Deny("invalid sky chat content"))
	}
	r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return fail(err)
	}
	scope, err := m.Context.Engine.SkyBattleChatScopeName(r, wire)
	if err != nil {
		return fail(err)
	}
	makers := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, scope: func() *storage.Role { return gameplay.ChatInitial(scope) }}
	var msg gameplay.ChatMessage
	_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("sky chat role mismatch")
		}
		var er error
		msg, er = m.Context.Engine.SkyBattleChatSend(rs[world], rs[scope], rs[s.Account], wire, content, kind)
		return er
	})
	if err != nil {
		return fail(err)
	}
	if _, ok := s.ChatRooms[wire]; !ok {
		s.ChatRooms[wire] = message.ChatCursor{Scope: scope, After: msg.ID - 1}
	}
	// Send is already durable. A failed refresh cannot turn it into a refusal
	// inviting a duplicate; the unchanged cursor will recover on heartbeat.
	var pushes []proto.Push
	list, last, actual, refreshErr := m.skyBattleChatRead(s, wire, s.ChatRooms[wire].After, world)
	if refreshErr == nil && actual == scope {
		s.ChatRooms[wire] = message.ChatCursor{Scope: scope, After: last}
		if len(list) > 0 {
			pushes = []proto.Push{{Sequence: -3, OpCode: 111, Data: map[string]any{"dataList": list}}}
		}
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}, Pushes: pushes}, nil
}
