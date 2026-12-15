package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"unicode/utf16"
)

func (m *Module) registerWarOfficial(reg *message.Registry, world string) {
	for _, op := range []string{"getOfficialList", "getJoinUnionInfo", "getJobAppointList", "appointJob"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj, err := message.Object(q.Data)
			if q.Data == nil {
				obj = map[string]any{}
				err = nil
			}
			if err != nil {
				return bad("invalid official request")
			}
			args := gameconfig.Row{}
			if op == "getOfficialList" || op == "getJoinUnionInfo" {
				if len(obj) != 0 {
					return bad("unexpected official fields")
				}
			}
			if op == "getJobAppointList" {
				if len(obj) != 2 {
					return bad("invalid official query fields")
				}
				if _, ok := obj["findUnionId"]; !ok {
					return bad("missing union filter")
				}
				if raw := obj["findUnionId"]; raw != nil {
					n, ok := message.Integer(raw)
					if !ok || n < 0 || n > 9007199254740991 {
						return bad("invalid union filter")
					}
					args["findUnionId"] = n
				}
				text, ok := obj["findText"].(string)
				if !ok || len(utf16.Encode([]rune(text))) > 100 {
					return bad("invalid name filter")
				}
				args["findText"] = text
			}
			if op == "appointJob" {
				if len(obj) < 1 || len(obj) > 2 {
					return bad("invalid appointment fields")
				}
				for key := range obj {
					if key != "job" && key != "roleId" {
						return bad("unknown appointment field")
					}
				}
				job, ok := message.Integer(obj["job"])
				if !ok || job <= 1 || job > 9007199254740991 {
					return bad("invalid official job")
				}
				args["job"] = job
				if raw := obj["roleId"]; raw != nil {
					n, ok := message.Integer(raw)
					if !ok || n < 0 || n > 9007199254740991 {
						return bad("invalid appointed role")
					}
					args["roleId"] = n
				}
			}
			initial := func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
			}
			shared, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.WarIntelParticipants(shared)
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
					return gameplay.Deny("war official owner mismatch")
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
				out, er = m.Context.Engine.WarOfficialCommand(rs[world], actor, rs, op, args)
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
