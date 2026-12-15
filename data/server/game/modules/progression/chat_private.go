package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPrivateChat(reg *message.Registry) {
	for _, op := range []string{"friendUnread", "clearFriendUnread"} {
		reg.Register("chat", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if m.Context.Engine != nil && m.Context.Engine.ChatClosed {
				if op == "friendUnread" {
					return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"unreadList": []gameplay.ChatUnread{}}}}, nil
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
			}
			obj, err := message.Object(q.Data)
			if q.Data == nil && op == "friendUnread" {
				obj = map[string]any{}
				err = nil
			}
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid private chat request")}, nil
			}
			var list []gameplay.ChatUnread
			var seq int64
			_, err = m.Context.Store.Transaction(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) }, func(r *storage.Role) error {
				if r.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				if op == "clearFriendUnread" {
					wire, ok := obj["roomId"].(string)
					if !ok || len(obj) != 1 {
						return gameplay.Deny("invalid private room")
					}
					return gameplay.ChatPrivateClear(r, wire)
				}
				if len(obj) != 0 {
					return gameplay.Deny("unexpected unread arguments")
				}
				var er error
				list, seq, er = m.Context.Engine.ChatPrivateUnread(r)
				return er
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			out := map[string]any{}
			if op == "friendUnread" {
				out["unreadList"] = list
				if !s.PrivateChatReady {
					s.PrivateChatReady = true
					s.PrivateChatAfter = seq
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
		})
	}
}

func (m *Module) privateChat(s *message.Session, q proto.Request, op string, obj map[string]any, wire string) (message.Result, error) {
	if m.Context.Engine != nil && m.Context.Engine.ChatClosed {
		if op == "pull" {
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"msgList": []gameplay.ChatMessage{}}}}, nil
		}
		return message.Result{Response: proto.Refuse(q.Sequence, "聊天已关闭")}, nil
	}
	deny := func(text string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, text)}, nil
	}
	r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	if r.ID != s.RoleID {
		return deny("role ownership mismatch")
	}
	// The client enters the parameterless private-channel tab as "1019-".
	// Read this account's durable inbox, never a global or fabricated room.
	// This overview does not clear unread counts or consume live cursors.
	if wire == "1019-" {
		if op != "pull" || len(obj) != 1 {
			return deny("private channel overview is read-only")
		}
		list, _, er := m.Context.Engine.ChatPrivateRead(r, 0)
		if er != nil {
			return message.Result{}, er
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"msgList": list}}}, nil
	}
	peer, err := gameplay.ChatPrivatePeer(r.ID, wire)
	if err != nil {
		return deny(err.Error())
	}
	scope, err := m.Context.Engine.ChatScope(r, wire)
	if err != nil {
		return deny(err.Error())
	}
	if op == "pull" {
		if len(obj) != 1 {
			return deny("unexpected private history arguments")
		}
		room, er := m.Context.Store.LoadOrCreate(scope, func() *storage.Role { return gameplay.ChatInitial(scope) })
		if er != nil {
			return message.Result{}, er
		}
		list, _, er := gameplay.ChatRead(room, 0)
		if er != nil {
			return message.Result{}, er
		}
		list, er = gameplay.ChatFilter(r, list)
		if er != nil {
			return message.Result{}, er
		}
		if len(list) > 0 {
			if s.PrivateChatSeen == nil {
				s.PrivateChatSeen = map[string]int64{}
			}
			for _, msg := range list {
				s.PrivateChatSeen[wire] = max(s.PrivateChatSeen[wire], msg.ID)
			}
		}
		if !s.PrivateChatReady {
			_, seq, er := m.Context.Engine.ChatPrivateUnread(r)
			if er != nil {
				return message.Result{}, er
			}
			s.PrivateChatReady = true
			s.PrivateChatAfter = seq
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"msgList": list}}}, nil
	}
	content, ok := obj["content"].(string)
	kind, valid := message.Integer(obj["contentType"])
	if !ok || !valid {
		return deny("invalid private message")
	}
	found, err := m.Context.Store.RolesByID([]int64{peer})
	if err != nil {
		return message.Result{}, err
	}
	target := found[peer]
	if target == nil || target.Account == s.Account {
		return deny("private target unavailable")
	}
	server := gameplay.Get(r, 1061)
	var before int64
	_, err = m.Context.Store.TransactionMany(map[string]func() *storage.Role{
		s.Account:      func() *storage.Role { return m.Context.Initialize(s.Account) },
		target.Account: func() *storage.Role { return m.Context.Initialize(target.Account) },
		scope:          func() *storage.Role { return gameplay.ChatInitial(scope) },
	}, func(rs map[string]*storage.Role) error {
		actor := rs[s.Account]
		if actor.ID != s.RoleID || gameplay.Get(actor, 1061) != server {
			return gameplay.Deny("private role ownership changed")
		}
		var er error
		_, before, er = m.Context.Engine.ChatPrivateSend(rs[scope], actor, rs[target.Account], wire, content, kind)
		return er
	})
	if gameplay.IsRefusal(err) {
		return deny(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	if !s.PrivateChatReady {
		s.PrivateChatReady = true
		s.PrivateChatAfter = before
	}
	pushes, err := m.pollChat(s)
	if err != nil {
		pushes = nil
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}, Pushes: pushes}, nil
}
