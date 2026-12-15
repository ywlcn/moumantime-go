package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBless(reg *message.Registry) {
	reg.Register("record", "getRecord", func(s *message.Session, q proto.Request) (message.Result, error) {
		if obj, err := message.Object(q.Data); err == nil {
			if typ, ok := message.Integer(obj["type"]); ok && typ == 16 {
				shared, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
				if err != nil {
					return message.Result{}, err
				}
				return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.UnionBossFightRecords(shared, r) })
			}
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid record query")
			}
			typ, ok := message.Integer(obj["type"])
			if !ok || typ != 6 {
				return nil, gameplay.Deny("record type not implemented")
			}
			return m.Context.Engine.BlessRecords(r)
		})
	})
	reg.Register("bless", "bless", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid blessing request")}, nil
		}
		id, ok := message.Integer(obj["targetId"])
		if !ok || id <= 0 || id == s.RoleID {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid blessing target")}, nil
		}
		rows, err := m.Context.Store.RolesByID([]int64{id})
		if err != nil {
			return message.Result{}, err
		}
		target := rows[id]
		if target == nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "blessing target not found")}, nil
		}
		initializers := map[string]func() *storage.Role{
			s.Account:      func() *storage.Role { return m.Context.Initialize(s.Account) },
			target.Account: func() *storage.Role { return target },
		}
		roles, err := m.Context.Store.TransactionMany(initializers, func(roles map[string]*storage.Role) error {
			actor, recipient := roles[s.Account], roles[target.Account]
			if actor.ID != s.RoleID || recipient.ID != id {
				return gameplay.Deny("role ownership mismatch")
			}
			for _, r := range []*storage.Role{actor, recipient} {
				if err := m.Context.Engine.Sync(r); err != nil {
					return err
				}
			}
			if err := m.Context.Engine.BlessOther(actor, recipient); err != nil {
				return err
			}
			for _, r := range []*storage.Role{actor, recipient} {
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
		m.Context.MarkChanged(target.Account)
		dt, err := roles[s.Account].Snapshot()
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}, Changed: dt}}, nil
	})
	reg.Register("mods", "unlock", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid module unlock request")
			}
			id, ok := message.Integer(obj["modTid"])
			if !ok {
				return nil, gameplay.Deny("invalid module ID")
			}
			return map[string]any{}, m.Context.Engine.UnlockModule(r, id)
		})
	})
	reg.Register("mods", "gainPreviewReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid module preview request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid module preview ID")
			}
			return m.Context.Engine.ModPreviewReward(r, id)
		})
	})
	reg.Register("bless", "adBless", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			return map[string]any{}, m.Context.Engine.AdBless(r)
		})
	})
}
