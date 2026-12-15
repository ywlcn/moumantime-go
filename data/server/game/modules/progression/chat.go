package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sort"
	"strings"
)

func (m *Module) registerChat(reg *message.Registry, worlds ...string) {
	skyWorld := unionAccount
	if len(worlds) > 0 {
		skyWorld = worlds[0]
	}
	m.registerChatBlacklist(reg)
	m.registerPrivateChat(reg)
	for _, op := range []string{"pull", "send"} {
		reg.Register("chat", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			if m.Context.Engine != nil && m.Context.Engine.ChatClosed {
				if op == "pull" {
					return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"msgList": []gameplay.ChatMessage{}}}}, nil
				}
				return message.Result{Response: proto.Refuse(q.Sequence, "聊天已关闭")}, nil
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chat request")}, nil
			}
			wire, ok := obj["roomId"].(string)
			if !ok || len(wire) > 100 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chat room")}, nil
			}
			if gameplay.SkyBattleChatWire(wire) {
				return m.skyBattleChat(s, q, op, obj, wire, skyWorld)
			}
			if strings.HasPrefix(wire, "1019-") {
				return m.privateChat(s, q, op, obj, wire)
			}
			r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			if r.ID != s.RoleID {
				return message.Result{Response: proto.Refuse(q.Sequence, "role ownership mismatch")}, nil
			}
			scope, err := m.Context.Engine.ChatScope(r, wire)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if s.ChatRooms == nil {
				s.ChatRooms = map[string]message.ChatCursor{}
			}
			if _, ok := s.ChatRooms[wire]; !ok && len(s.ChatRooms) >= 8 {
				return message.Result{Response: proto.Refuse(q.Sequence, "too many chat subscriptions")}, nil
			}
			if op == "pull" {
				room, err := m.Context.Store.LoadOrCreate(scope, func() *storage.Role { return gameplay.ChatInitial(scope) })
				if err != nil {
					return message.Result{}, err
				}
				list, last, err := gameplay.ChatRead(room, 0)
				if err != nil {
					return message.Result{}, err
				}
				list, err = gameplay.ChatFilter(r, list)
				if err != nil {
					return message.Result{}, err
				}
				s.ChatRooms[wire] = message.ChatCursor{Scope: scope, After: last}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"msgList": list}}}, nil
			}
			content, ok := obj["content"].(string)
			kind, valid := message.Integer(obj["contentType"])
			if !ok || !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid chat content")}, nil
			}
			var msg gameplay.ChatMessage
			initializers := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, scope: func() *storage.Role { return gameplay.ChatInitial(scope) }}
			targetAccount := ""
			if kind == 15 {
				ref, er := gameplay.ParseSeaChat(content)
				if er != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
				}
				found, er := m.Context.Store.RolesByID([]int64{ref.PlayerID})
				if er != nil {
					return message.Result{}, er
				}
				target := found[ref.PlayerID]
				if target == nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "shared ship owner unavailable")}, nil
				}
				targetAccount = target.Account
				initializers[targetAccount] = func() *storage.Role { return m.Context.Initialize(targetAccount) }
			}
			_, err = m.Context.Store.TransactionMany(initializers, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				var err error
				if kind == 15 {
					msg, err = m.Context.Engine.SeaChatShare(rs[scope], rs[s.Account], rs[targetAccount], wire, content)
				} else {
					msg, err = m.Context.Engine.ChatSend(rs[scope], rs[s.Account], wire, content, kind)
				}
				return err
			})
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			// Do not advance an existing cursor: another sender may have committed
			// between this connection's last read and this send.
			if _, ok := s.ChatRooms[wire]; !ok {
				s.ChatRooms[wire] = message.ChatCursor{Scope: scope, After: msg.ID - 1}
			}
			pushes, err := m.pollChatWorld(s, skyWorld)
			if err != nil {
				// The send is already committed. Keep the cursor for the next
				// heartbeat instead of reporting a failed send that invites retry.
				pushes = nil
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}, Pushes: pushes}, nil
		})
	}
	reg.PollPushes = func(s *message.Session) ([]proto.Push, error) { return m.pollChatWorld(s, skyWorld) }
}

func (m *Module) pollChat(s *message.Session) ([]proto.Push, error) {
	return m.pollChatWorld(s, unionAccount)
}
func (m *Module) pollChatWorld(s *message.Session, skyWorld string) ([]proto.Push, error) {
	if m.Context.Engine != nil && m.Context.Engine.ChatClosed {
		return nil, nil
	}
	if !s.Authenticated || (s.CheckAuth != nil && !s.CheckAuth()) || (len(s.ChatRooms) == 0 && !s.PrivateChatReady) {
		return nil, nil
	}
	r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return nil, err
	}
	if r.ID != s.RoleID {
		return nil, nil
	}
	keys := make([]string, 0, len(s.ChatRooms))
	for key := range s.ChatRooms {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	all := []gameplay.ChatMessage{}
	updates := map[string]message.ChatCursor{}
	privateAfter := s.PrivateChatAfter
	privateSeen := map[string]int64{}
	for wire, last := range s.PrivateChatSeen {
		privateSeen[wire] = last
	}
	if s.PrivateChatReady {
		list, last, er := m.Context.Engine.ChatPrivateRead(r, s.PrivateChatAfter)
		if er != nil {
			return nil, er
		}
		for _, msg := range list {
			if msg.ID > privateSeen[msg.RoomID] {
				all = append(all, msg)
				privateSeen[msg.RoomID] = msg.ID
			}
		}
		privateAfter = last
	}
	for _, wire := range keys {
		cursor := s.ChatRooms[wire]
		if gameplay.SkyBattleChatWire(wire) {
			list, last, scope, er := m.skyBattleChatRead(s, wire, cursor.After, skyWorld)
			if gameplay.IsRefusal(er) {
				delete(s.ChatRooms, wire)
				continue
			}
			if er != nil {
				return nil, er
			}
			if scope != cursor.Scope {
				delete(s.ChatRooms, wire)
				continue
			}
			all = append(all, list...)
			updates[wire] = message.ChatCursor{Scope: scope, After: last}
			continue
		}
		scope, err := m.Context.Engine.ChatScope(r, wire)
		if err != nil || scope != cursor.Scope {
			delete(s.ChatRooms, wire)
			continue
		}
		room, err := m.Context.Store.LoadOrCreate(scope, func() *storage.Role { return gameplay.ChatInitial(scope) })
		if err != nil {
			return nil, err
		}
		list, last, err := gameplay.ChatRead(room, cursor.After)
		if err != nil {
			return nil, err
		}
		list, err = gameplay.ChatFilter(r, list)
		if err != nil {
			return nil, err
		}
		all = append(all, list...)
		updates[wire] = message.ChatCursor{Scope: scope, After: last}
	}
	for wire, cursor := range updates {
		s.ChatRooms[wire] = cursor
	}
	s.PrivateChatAfter = privateAfter
	s.PrivateChatSeen = privateSeen
	if len(all) == 0 {
		return nil, nil
	}
	return []proto.Push{{Sequence: -3, OpCode: 111, Data: map[string]any{"dataList": all}}}, nil
}

func (m *Module) registerChatBlacklist(reg *message.Registry) {
	for _, op := range []string{"getBlackPlayerList", "addBlackPlayer", "delPlayerBlack"} {
		reg.Register("chat", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			var list []gameplay.ChatBlackPlayer
			r, err := m.Context.Store.Transaction(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) }, func(r *storage.Role) error {
				if r.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				if op == "getBlackPlayerList" {
					var err error
					list, err = gameplay.ChatBlackList(r)
					return err
				}
				obj, err := message.Object(q.Data)
				if err != nil {
					return gameplay.Deny("invalid blacklist request")
				}
				if op == "addBlackPlayer" {
					id, ok := message.Integer(obj["playerId"])
					sid, valid := message.Integer(obj["serverId"])
					if !ok || !valid {
						return gameplay.Deny("invalid blacklist target")
					}
					list, err = m.Context.Engine.ChatBlackChange(r, &gameplay.ChatBlackPlayer{PlayerID: id, ServerID: sid}, nil)
				} else {
					ids, parseErr := integers(obj["playerIdList"])
					if parseErr != nil || len(ids) > 50 {
						return gameplay.Deny("invalid blacklist removal")
					}
					list, err = m.Context.Engine.ChatBlackChange(r, nil, ids)
				}
				return err
			})
			_ = r
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			ids := []int64{}
			for _, p := range list {
				ids = append(ids, p.PlayerID)
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"blackPlayerInfoList": list}}, Pushes: []proto.Push{{Sequence: -3, OpCode: 203207, Data: map[string]any{"playerId": ids}}}}, nil
		})
	}
}
