package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerEmbassy(reg *message.Registry) {
	for _, op := range []string{"enterMyRoom", "enterOtherRoom", "getApplyList", "relationList", "selectGiantList", "unlockSeat", "apply", "agreeApply", "rejectApply", "cancelApply", "removeRelation", "changeGiant", "writeMessage", "readMessage", "messageRecordList", "otherMessageRecordList"} {
		reg.Register("embassy", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := map[string]any{}
			if q.Data != nil {
				input, err := message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid embassy request")}, nil
				}
				for key, value := range input {
					args[key] = value
				}
			}
			for key, value := range args {
				switch key {
				case "clearPropData":
					if _, ok := value.(bool); !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid embassy flag")}, nil
					}
				case "content", "messageId":
					if _, ok := value.(string); !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid embassy text")}, nil
					}
				case "otherPlayerId", "appointPlayerId", "fromPlayerId", "partnerPlayerId", "toPlayerId", "roomOwner", "seatId", "myGiantId", "myNewGiant":
					n, ok := message.Integer(value)
					if !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid embassy integer")}, nil
					}
					args[key] = n
				default:
					return message.Result{Response: proto.Refuse(q.Sequence, "unknown embassy field")}, nil
				}
			}
			key := ""
			switch op {
			case "enterOtherRoom", "removeRelation", "readMessage", "messageRecordList":
				key = "otherPlayerId"
			case "apply", "cancelApply":
				key = "appointPlayerId"
			case "agreeApply", "rejectApply":
				key = "fromPlayerId"
			case "changeGiant":
				key = "partnerPlayerId"
			case "writeMessage":
				key = "toPlayerId"
			case "otherMessageRecordList":
				key = "roomOwner"
			}
			ids := []int64{}
			if key != "" {
				id, exists := args[key]
				if !exists {
					return message.Result{Response: proto.Refuse(q.Sequence, "missing embassy participant")}, nil
				}
				ids = append(ids, gameconfig.Number(id))
			}
			if op == "rejectApply" && len(ids) == 1 && ids[0] == 0 {
				r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if err != nil {
					return message.Result{}, err
				}
				state, err := gameplay.ReadEmbassy(r)
				if err != nil {
					return message.Result{}, err
				}
				ids = nil
				for id := range state.Incoming {
					ids = append(ids, id)
				}
			}
			if len(ids) > 100 {
				return message.Result{Response: proto.Refuse(q.Sequence, "too many embassy participants")}, nil
			}
			initial := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			accounts := []string{}
			if len(ids) > 0 {
				found, err := m.Context.Store.RolesByID(ids)
				if err != nil {
					return message.Result{}, err
				}
				for _, id := range ids {
					r := found[id]
					if r == nil || id == s.RoleID {
						return message.Result{Response: proto.Refuse(q.Sequence, "embassy participant unavailable")}, nil
					}
					account := r.Account
					initial[account] = func() *storage.Role { return m.Context.Initialize(account) }
					accounts = append(accounts, account)
				}
			}
			var data any
			roles, err := m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("role ownership mismatch")
				}
				for _, r := range rs {
					if err := m.Context.Engine.Sync(r); err != nil {
						return err
					}
				}
				if len(accounts) == 0 {
					var err error
					if op == "rejectApply" {
						data = []any{}
						return nil
					}
					data, err = m.Context.Engine.EmbassyCommand(actor, nil, op, args)
					if err != nil {
						return err
					}
					return m.Context.Engine.Sync(actor)
				}
				for _, account := range accounts {
					var err error
					data, err = m.Context.Engine.EmbassyCommand(actor, rs[account], op, args)
					if err != nil {
						return err
					}
				}
				for _, r := range rs {
					if err := m.Context.Engine.Sync(r); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			if op == "relationList" {
				// The client dereferences cache.getRole without a nil check. Old
				// blessing references may outlive their role in imported saves.
				rows, ok := data.([]any)
				if !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid embassy relation list")}, nil
				}
				candidateIDs := make([]int64, 0, len(rows))
				for _, raw := range rows {
					if row, ok := raw.(map[string]any); ok {
						candidateIDs = append(candidateIDs, gameconfig.Number(row["otherPlayerId"]))
					}
				}
				found := map[int64]*storage.Role{}
				for start := 0; start < len(candidateIDs); start += 100 {
					batch, err := m.Context.Store.RolesByID(candidateIDs[start:min(start+100, len(candidateIDs))])
					if err != nil {
						return message.Result{}, err
					}
					for id, peer := range batch {
						found[id] = peer
					}
				}
				filtered := make([]any, 0, len(rows))
				server := gameplay.Get(roles[s.Account], 1061)
				for _, raw := range rows {
					row, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					id := gameconfig.Number(row["otherPlayerId"])
					peer := found[id]
					if peer != nil && peer.ID != s.RoleID && server > 0 && gameplay.Get(peer, 1061) == server {
						filtered = append(filtered, row)
					}
				}
				data = filtered
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			out := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
			mutates := op == "apply" || op == "agreeApply" || op == "rejectApply" || op == "cancelApply" || op == "removeRelation" || op == "changeGiant" || op == "writeMessage" || op == "unlockSeat"
			if mutates {
				for account := range roles {
					m.Context.MarkChanged(account)
					push := proto.Push{Sequence: -3, OpCode: 148020, Data: map[string]any{"dataChange": true}}
					if account == s.Account {
						out.Pushes = append(out.Pushes, push)
					} else {
						m.Context.Enqueue(account, push)
					}
				}
			}
			return out, nil
		})
	}
}
