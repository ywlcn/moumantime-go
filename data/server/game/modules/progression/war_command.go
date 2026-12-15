package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarCommand(reg *message.Registry, world string) {
	for _, op := range []string{"getMemInfoList", "appointCommander", "setTargetCity"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			fields := []string{}
			if op == "appointCommander" {
				fields = []string{"roleId", "up"}
			}
			if op == "setTargetCity" {
				fields = []string{"cityTid", "up"}
				raw, er := message.Object(q.Data)
				if er == nil && raw["up"] == true {
					fields = append(fields, "text")
				}
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad("invalid war command fields")
			}
			args := gameconfig.Row{}
			if op != "getMemInfoList" {
				key := "roleId"
				if op == "setTargetCity" {
					key = "cityTid"
				}
				id, ok := message.Integer(obj[key])
				up, bok := obj["up"].(bool)
				if !ok || id <= 0 || id > 9007199254740991 || !bok {
					return bad("invalid war command argument")
				}
				args[key], args["up"] = id, up
				if op == "setTargetCity" {
					text, tok := obj["text"].(string)
					if up && !tok {
						return bad("missing target notice")
					}
					if raw, exists := obj["text"]; exists {
						if _, ok := raw.(string); !ok {
							return bad("invalid target notice")
						}
					}
					args["text"] = text
				}
			}
			initial := func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
			}
			shared, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.UnionParticipants(shared, s.RoleID, 0, 0)
			if err != nil {
				return message.Result{}, err
			}
			inits := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, acc := range accounts {
				inits[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
			}
			var out any
			roles, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("war command owner mismatch")
				}
				if er := m.Context.Engine.WarWorldClockSync(rs[world], rs); er != nil {
					return er
				}
				for acc, r := range rs {
					if acc != world {
						if er := m.Context.Engine.Sync(r); er != nil {
							return er
						}
					}
				}
				var er error
				out, er = m.Context.Engine.WarCommandCommand(rs[world], actor, rs, op, args)
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			for acc := range roles {
				if acc != world {
					m.Context.MarkChanged(acc)
				}
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
		})
	}
}
