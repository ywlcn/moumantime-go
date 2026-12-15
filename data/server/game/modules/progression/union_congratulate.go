package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerUnionCongratulate(reg *message.Registry, world string) {
	for _, op := range []string{"initiate", "congratulate", "markViewed", "participationCount", "settlement"} {
		reg.Register("unionCongratulate", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid congratulations request")}, nil
			}
			fields := []string{"congratulateId"}
			if op == "initiate" {
				fields = []string{"tid"}
			}
			if op == "markViewed" {
				fields = []string{"ids"}
			}
			if op == "participationCount" {
				fields = []string{"congratulateIds"}
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			var tid int64
			var id string
			ids := []string{}
			if op == "initiate" {
				v, ok := message.Integer(obj["tid"])
				if !ok || v <= 0 {
					return bad()
				}
				tid = v
			} else if op == "markViewed" || op == "participationCount" {
				raw, ok := obj[fields[0]].([]any)
				if !ok || len(raw) > 100 {
					return bad()
				}
				seen := map[string]bool{}
				for _, v := range raw {
					id, ok := v.(string)
					if !ok || len(id) == 0 || len(id) > 100 || seen[id] {
						return bad()
					}
					seen[id] = true
					ids = append(ids, id)
				}
			} else {
				v, ok := obj["congratulateId"].(string)
				if !ok || len(v) == 0 || len(v) > 100 {
					return bad()
				}
				id = v
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad()
			}
			var out any
			var recipients map[string]bool
			var cards []any
			var got, viewed []string
			rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
				return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("congratulation role mismatch")
				}
				var er error
				out, er = m.Context.Engine.LimitedReceipt(actor, nonce, q.Sequence, "unionCongratulate."+op, obj, func(r *storage.Role) (any, error) {
					v, receivers, er := m.Context.Engine.UnionCongratulate(rs[world], r, op, tid, id, ids)
					recipients = receivers
					return v, er
				})
				if er != nil {
					return er
				}
				cards, got, viewed, er = m.Context.Engine.UnionCongratulateSnapshot(rs[world], actor)
				return er
			})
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
			m.Context.MarkChanged(s.Account)
			pushes := []proto.Push{{Sequence: -3, OpCode: 611851, Data: map[string]any{"full": true, "cards": cards}}, {Sequence: -3, OpCode: 611852, Data: map[string]any{"full": true, "ids": got}}, {Sequence: -3, OpCode: 611853, Data: map[string]any{"full": true, "ids": viewed}}}
			if op == "initiate" && len(recipients) > 0 {
				if row, ok := out.(map[string]any); ok {
					for account := range recipients {
						if account != s.Account {
							m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 611851, Data: map[string]any{"full": false, "cards": []any{row["card"]}}})
						}
					}
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}, Pushes: pushes}, nil
		})
	}
}
