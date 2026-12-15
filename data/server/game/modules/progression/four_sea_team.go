package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerFourSeaTeams(reg *message.Registry) {
	m.registerLocalFourSea(reg)
	m.registerFourSeaTeamsWorld(reg, "\x00system/fourSea/teams/866")
}
func (m *Module) registerFourSeaTeamsWorld(reg *message.Registry, world string) {
	for _, op := range []string{"teamCreate", "joinTeam", "teamApplyCancel", "teamApplyAgree", "teamApplyRefused", "quitTeam", "kickOutTeam", "teamInfo", "teamList", "delTeamNotify"} {
		reg.Register("fourSea", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("fourSea identity unavailable")
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad("invalid fourSea fields")
			}
			fields := []string{"activityId"}
			switch op {
			case "teamCreate":
				fields = append(fields, "teamName", "firstCreateFlg")
			case "joinTeam", "teamApplyCancel", "teamInfo":
				fields = append(fields, "teamId")
			case "teamApplyAgree", "kickOutTeam":
				fields = append(fields, "playerId")
			case "teamList":
				fields = append(fields, "type", "page")
			}
			if len(obj) != len(fields) {
				return bad("invalid fourSea fields")
			}
			args := gameconfig.Row{}
			for _, key := range fields {
				switch key {
				case "teamName":
					v, ok := obj[key].(string)
					if !ok {
						return bad("invalid team name")
					}
					args[key] = v
				case "firstCreateFlg":
					v, ok := obj[key].(bool)
					if !ok {
						return bad("invalid first-create flag")
					}
					args[key] = v
				default:
					n, ok := message.Integer(obj[key])
					if !ok || n < 0 || n > 9007199254740991 || n == 0 && key != "type" && key != "page" {
						return bad("invalid fourSea number")
					}
					args[key] = n
				}
			}
			if args.N("activityId") != 866 {
				return bad("fourSea activity mismatch")
			}
			wi := func() *storage.Role {
				return &storage.Role{ID: 9000000001866, Account: world, Attributes: map[string]any{}}
			}
			w, err := m.Context.Store.LoadOrCreate(world, wi)
			if err != nil {
				return message.Result{}, err
			}
			if _, err = gameplay.FourSeaBoundTeamRules(w); err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			accounts, err := gameplay.FourSeaTeamParticipants(w)
			if err != nil {
				return message.Result{}, err
			}
			makers := map[string]func() *storage.Role{world: wi, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, account := range accounts {
				makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired activity sequence")
			}
			var data any
			var notices []gameplay.FourSeaTeamNotice
			var dirty []string
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID || actor.Account != s.Account {
					return gameplay.Deny("fourSea identity changed")
				}
				rules, er := gameplay.FourSeaBoundTeamRules(rs[world])
				if er != nil {
					return er
				}
				prior := map[string][2]int64{}
				for account, role := range rs {
					if account == world || role == nil {
						continue
					}
					prior[account] = [2]int64{role.Revision, role.Records}
				}
				data, er = m.Context.Engine.LimitedReceipt(actor, nonce, q.Sequence, "fourSea."+op, args, func(c *storage.Role) (any, error) {
					out, n, err := m.Context.Engine.FourSeaTeamCommand(rs[world], c, rs, rules, op, args)
					notices = n
					return out, err
				})
				if er != nil {
					return er
				}
				dirty = nil
				for account, role := range rs {
					if account == world || role == nil {
						continue
					}
					prev := prior[account]
					if role.Revision == prev[0] && role.Records == prev[1] {
						continue
					}
					if er = m.Context.Engine.Sync(role); er != nil {
						return er
					}
					dirty = append(dirty, account)
				}
				return nil
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			for _, account := range dirty {
				m.Context.MarkChanged(account)
			}
			// Native dedicated notifications only; no fabricated enterAct/userData
			// payload is broadcast while exploration bootstrap remains unavailable.
			for _, n := range notices {
				m.Context.Enqueue(n.Account, proto.Push{Sequence: -3, OpCode: int(n.Opcode), Data: n.Data})
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
