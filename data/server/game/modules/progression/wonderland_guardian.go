package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWonderlandGuardian(reg *message.Registry, world string) {
	for _, op := range []string{"battleFieldEnter", "battleFieldOperate", "battleFieldData", "battleFieldLeave"} {
		reg.Register("wonderland", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "battleFieldEnter" {
				keys = append(keys, "type", "position", "islandId", "bossId")
			}
			helperIDs := []int64{}
			if op == "battleFieldOperate" {
				keys = append(keys, "type", "targetUserId", "unionUserId", "autoFlag")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland battle request")}, nil
			}
			obj, err := egyptRequest(q, keys...)
			if err != nil {
				return bad()
			}
			activity, ok := message.Integer(obj["activityId"])
			if !ok || activity != 819 {
				return bad()
			}
			kind, island, target := int64(0), int64(0), int64(0)
			pos := gameplay.WonderlandPosition{}
			if op == "battleFieldEnter" || op == "battleFieldOperate" {
				kind, ok = message.Integer(obj["type"])
				if !ok || (kind != 1 && !(op == "battleFieldEnter" && kind == 2)) {
					return bad()
				}
			}
			if op == "battleFieldEnter" && kind == 2 {
				target, ok = message.Integer(obj["bossId"])
				if !ok || target <= 0 || obj["position"] != nil || obj["islandId"] != nil {
					return bad()
				}
			}
			if op == "battleFieldEnter" && kind == 1 {
				island, ok = message.Integer(obj["islandId"])
				if !ok {
					return bad()
				}
				target, ok = message.Integer(obj["bossId"])
				if !ok || target != 0 {
					return bad()
				}
				p, er := message.Object(obj["position"])
				if er != nil || len(p) != 2 {
					return bad()
				}
				pos.X, ok = message.Integer(p["x"])
				if !ok {
					return bad()
				}
				pos.Y, ok = message.Integer(p["y"])
				if !ok {
					return bad()
				}
			}
			if op == "battleFieldOperate" {
				target, ok = message.Integer(obj["targetUserId"])
				if !ok {
					return bad()
				}
				helpers, ok := obj["unionUserId"].([]any)
				if obj["unionUserId"] == nil {
					helpers = []any{}
					ok = true
				}
				if !ok || len(helpers) > 2 || (obj["autoFlag"] != false && obj["autoFlag"] != true) {
					return bad()
				}
				for _, v := range helpers {
					id, ok := message.Integer(v)
					if !ok || id <= 0 {
						return bad()
					}
					helperIDs = append(helperIDs, id)
				}
			}
			var out, push any
			var realtime map[string][]*gameplay.WonderlandRealtimePush
			var recipients map[string]int64
			bossAttack := op == "battleFieldOperate" && m.Context.Engine.Config.Get("WonderlandMonster", target).N("type") == 3
			var nonce string
			if bossAttack {
				var stale bool
				nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
				if err != nil {
					return message.Result{}, err
				}
				if stale || len(helperIDs) > 0 || obj["autoFlag"] == true {
					return bad()
				}
			}

			makeWorld := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			makers := map[string]func() *storage.Role{world: makeWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			if len(helperIDs) > 0 {
				shared, er := m.Context.Store.LoadOrCreate(world, makeWorld)
				if er != nil {
					return message.Result{}, er
				}
				actor, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if er != nil {
					return message.Result{}, er
				}
				accounts, er := m.Context.Engine.WonderlandRosterAccounts(shared, actor)
				if er != nil {
					if gameplay.IsRefusal(er) {
						return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
					}
					return message.Result{}, er
				}
				for _, id := range helperIDs {
					found := false
					for account, want := range accounts {
						if want == id {
							found = true
							if account != s.Account {
								makers[account] = func() *storage.Role { return &storage.Role{Account: account} }
							}
						}
					}
					if !found {
						return message.Result{Response: proto.Refuse(q.Sequence, "wonderland helper unavailable")}, nil
					}
				}
			}
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				if rs[s.Account].ID != s.RoleID {
					return gameplay.Deny("wonderland role mismatch")
				}
				if obj["autoFlag"] == true {
					if er := m.Context.Engine.WonderlandHelperAllowed(rs[s.Account]); er != nil {
						return er
					}
				}
				var er error
				invoke := func(actor *storage.Role) (any, error) {
					var reply any
					reply, push, er = m.Context.Engine.WonderlandGuardian(rs[world], actor, op, activity, kind, island, target, pos, gameplay.WonderlandSupport{Roles: rs, IDs: helperIDs})
					if er == nil && bossAttack {
						realtime, er = m.Context.Engine.WonderlandRealtime(rs[world], actor, op)
					}
					return reply, er
				}
				if bossAttack {
					out, er = m.Context.Engine.LimitedReceipt(rs[s.Account], nonce, q.Sequence, "wonderland.bossAttack", obj, invoke)
				} else {
					out, er = invoke(rs[s.Account])
				}
				if er == nil && push != nil {
					recipients, er = gameplay.WonderlandGuardianRecipients(rs[world], rs[s.Account])
				}
				if er == nil && op != "battleFieldData" && !bossAttack {
					realtime, er = m.Context.Engine.WonderlandRealtime(rs[world], rs[s.Account], op)
				}
				return er
			})
			if errors.Is(err, gameplay.ErrUnionParticipants) {
				return message.Result{Response: proto.Refuse(q.Sequence, "wonderland members changed")}, nil
			}
			if gameplay.IsRefusal(err) {
				return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			res := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}
			m.enqueueWonderlandRealtime(realtime)
			if push != nil {
				for account := range recipients {
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 28869, Data: push})
				}
				for account := range rs {
					if account != world {
						m.Context.MarkChanged(account)
					}
				}
			}
			return res, nil
		})
	}
}
