package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
)

const teamPveLobbyAccount = "\x00system/team-pve-lobby"

func teamPveLobbyInitial(world string) *storage.Role {
	return &storage.Role{ID: 9000000000301, Account: world, Attributes: map[string]any{}}
}
func (m *Module) registerTeamPveLobby(reg *message.Registry) {
	m.registerTeamPveLobbyWorld(reg, teamPveLobbyAccount)
}
func (m *Module) registerTeamPveLobbyWorld(reg *message.Registry, world string) {
	m.registerTeamPveNext(reg, world)
	for _, op := range []string{"sweep", "buffList", "buffCountdown", "buffVote", "teamLock", "battle", "fightReport", "teamStepOut", "teamComeBack", "teamTakeOver", "difficulty", "difficultyConfig", "teamCreate", "teamMy", "teamList", "teamQuery", "teamFilter", "teamJoin", "teamApplyList", "teamApplyPermit", "teamApplyReject", "teamLeave", "teamKick", "teamTransfer", "teamDissolve", "teamReady", "teamUnready", "teamAutoReady", "embattle"} {
		reg.Register("teamPve", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid team pve arguments")}, nil
				}
			}
			fields := []string{}
			switch op {
			case "buffVote":
				fields = []string{"storey", "buffTid", "settle"}
			case "buffCountdown":
				fields = []string{"storey"}
			case "embattle":
				fields = []string{"petList", "ployList", "giantList", "carTid"}
			case "teamCreate":
				fields = []string{"teamName"}
			case "teamQuery", "teamJoin":
				fields = []string{"teamId"}
			case "teamFilter":
				fields = []string{"teamId", "serverId"}
			case "teamApplyPermit", "teamKick", "teamTransfer":
				fields = []string{"playerId"}
			}
			if len(obj) != len(fields) {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected team pve fields")}, nil
			}
			args := gameconfig.Row{}
			for _, field := range fields {
				raw, exists := obj[field]
				if !exists {
					return message.Result{Response: proto.Refuse(q.Sequence, "missing team pve field")}, nil
				}
				if op == "embattle" {
					continue
				}
				if field == "settle" {
					value, ok := raw.(bool)
					if !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid buff settlement flag")}, nil
					}
					args[field] = value
					continue
				}
				if field == "teamName" {
					name, ok := raw.(string)
					if !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid team pve name")}, nil
					}
					args[field] = name
				} else {
					n, ok := message.Integer(raw)
					if !ok || n < 1 || n > 9007199254740991 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid team pve number")}, nil
					}
					args[field] = n
				}
			}
			if op == "embattle" {
				var err error
				args, err = parseTeamPveFormation(obj)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
			}
			initialWorld := func() *storage.Role { return teamPveLobbyInitial(world) }
			var data any
			for attempt := 0; attempt < 4; attempt++ {
				actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if err != nil {
					return message.Result{}, err
				}
				shared, err := m.Context.Store.LoadOrCreate(world, initialWorld)
				if err != nil {
					return message.Result{}, err
				}
				required, err := m.Context.Engine.TeamPveParticipants(shared, actor, args.N("teamId"))
				if err != nil {
					return message.Result{}, err
				}
				inits := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: initialWorld}
				for _, account := range required {
					account := account
					if account == s.Account {
						continue
					}
					inits[account] = func() *storage.Role { return &storage.Role{Account: account, Attributes: map[string]any{}} }
				}
				changed := false
				var notices []*gameplay.TeamPveNoticePush
				roles, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
					r := rs[s.Account]
					if r.ID != s.RoleID {
						return gameplay.Deny("team pve actor ownership mismatch")
					}
					required, err := m.Context.Engine.TeamPveParticipants(rs[world], r, args.N("teamId"))
					if err != nil {
						return err
					}
					for _, account := range required {
						if rs[account] == nil {
							return gameplay.ErrTeamPveParticipants
						}
						if rs[account].ID <= 0 {
							return gameplay.Deny("related team pve player no longer exists")
						}
					}
					for account, peer := range rs {
						if account == world {
							continue
						}
						if account == s.Account || gameplay.Get(peer, 1301) > 0 || op == "teamApplyPermit" && peer.ID == args.N("playerId") {
							if err := m.Context.Engine.Sync(peer); err != nil {
								return err
							}
						}
						m.Context.Engine.TeamPveDaily(peer)
					}
					observed := map[string]any{}
					for key, value := range r.Attributes {
						observed[key] = value
					}
					before := string(rs[world].Data[gameplay.TeamPveLobbyKey])
					beforeTeam, err := m.Context.Engine.TeamPveLobbyView(rs[world], r)
					if err != nil {
						return err
					}
					data, err = m.Context.Engine.TeamPveLobbyCommand(rs[world], r, rs, op, args)
					if err != nil {
						return err
					}
					changed = before != string(rs[world].Data[gameplay.TeamPveLobbyKey])
					if changed {
						notices, err = m.Context.Engine.TeamPveCommandNotices(rs[world], r, rs, beforeTeam, op, args)
						if err != nil {
							return err
						}
					}
					if err := m.Context.Engine.Sync(r); err != nil {
						return err
					}
					return m.Context.Engine.ObserveActivities(r, observed)
				})
				if errors.Is(err, gameplay.ErrTeamPveParticipants) {
					continue
				}
				if err != nil {
					if err.Error() == "team pve buff selection required" {
						return message.Result{Response: proto.Response{Sequence: q.Sequence, Code: []any{int64(26019), []any{}}}}, nil
					}
					if gameplay.IsRefusal(err) {
						return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
					}
					return message.Result{}, err
				}
				dt, err := roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				for account, peer := range roles {
					if account == world || strings.HasPrefix(account, "\x00") {
						continue
					}
					m.Context.MarkChanged(account)
					if changed {
						team, err := m.Context.Engine.TeamPveLobbyView(roles[world], peer)
						if err != nil {
							return message.Result{}, err
						}
						m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 601551, Data: &gameplay.TeamPveLobbyPush{World: world, Team: team, SyncType: teamPveSyncType(op)}})
						enqueueState := func(code int, data any) error {
							notice, err := m.Context.Engine.TeamPveStateNotice(roles[world], peer, code, data)
							if err != nil {
								return err
							}
							if notice != nil {
								m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: code, Data: notice})
							}
							return nil
						}
						if op == "buffVote" || op == "buffCountdown" {
							if err := enqueueState(601556, data); err != nil {
								return message.Result{}, err
							}
						}
						if op == "battle" {
							if err := enqueueState(601555, data); err != nil {
								return message.Result{}, err
							}
						}
						if op == "teamLock" {
							if err := enqueueState(601554, map[string]any{"teamState": int64(1)}); err != nil {
								return message.Result{}, err
							}
						}
						if (op == "teamStepOut" || op == "teamComeBack") && team != nil && s.RoleID == team.Captain {
							if err := enqueueState(601557, map[string]any{"online": op == "teamComeBack"}); err != nil {
								return message.Result{}, err
							}
						}
					}
				}
				for _, notice := range notices {
					m.Context.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: notice.Kind, Data: notice})
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "team pve participants changed; retry")}, nil
		})
	}
}
