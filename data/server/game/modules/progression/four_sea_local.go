package progression

import (
	"errors"
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerLocalFourSea(reg *message.Registry) {
	for _, op := range []string{"enterAct", "leaveAct", "getUserInfo", "enterRegion", "explore", "playerActionExplore", "executeExplore", "playerOpenBox", "getEnemyId", "logBattleGround", "logPerson", "logMemberHelp", "logHelpAttack", "helpActionReward"} {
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
			case "logHelpAttack":
				fields = append(fields, "id", "playerId")
			case "helpActionReward":
				fields = append(fields, "id")
			case "getUserInfo":
				fields = append(fields, "playerId")
			case "enterRegion":
				fields = append(fields, "region", "consumeType")
			case "explore":
				fields = append(fields, "useCnt")
			case "playerActionExplore":
				fields = append(fields, "action")
			case "playerOpenBox":
				fields = append(fields, "boxId", "count")
			}
			if len(obj) != len(fields) {
				return bad("invalid fourSea fields")
			}
			args := gameconfig.Row{}
			for _, key := range fields {
				v, ok := message.Integer(obj[key])
				if !ok || v < 0 || v > 9007199254740991 {
					return bad("invalid fourSea number")
				}
				args[key] = v
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			world := gameplay.FourSeaLocalWorld
			boatWorld := fmt.Sprintf("\x00system/fourSea/%d", gameplay.Get(actor, 1061))
			wi := func() *storage.Role {
				return &storage.Role{ID: 9000000001866, Account: world, Attributes: map[string]any{}}
			}
			w, err := m.Context.Store.LoadOrCreate(world, wi)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.FourSeaTeamParticipants(w)
			if err != nil {
				return message.Result{}, err
			}
			makers := map[string]func() *storage.Role{world: wi, boatWorld: func() *storage.Role {
				return &storage.Role{ID: 9000000000866, Account: boatWorld, Attributes: map[string]any{}}
			}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			// Exploration and help can read or hit another player. Entering, leaving
			// and the logs only touch the caller, so they must not reload every
			// historical participant and rebuild that crowd on each click.
			needRoster := op == "explore" || op == "executeExplore" || op == "playerActionExplore" || op == "logMemberHelp" || op == "logHelpAttack" || op == "helpActionReward"
			if needRoster {
				for _, account := range accounts {
					makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
			} else if op == "getUserInfo" {
				target, err := gameplay.FourSeaParticipantAccount(w, args.N("playerId"))
				if err != nil {
					return message.Result{}, err
				}
				if target != "" {
					makers[target] = func() *storage.Role { return m.Context.Initialize(target) }
				}
			}
			nonce, stale, err := limitedActivityRequest(s, m.Context.Engine, q.Sequence)
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return bad("expired fourSea sequence")
			}
			var data any
			var notices []gameplay.FourSeaLocalNotice
			var dirty []string
			rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID {
					return gameplay.Deny("fourSea identity changed")
				}
				var er error
				if needRoster {
					var current []string
					current, er = gameplay.FourSeaTeamParticipants(rs[world])
					if er != nil {
						return er
					}
					for _, a := range current {
						if rs[a] == nil {
							return gameplay.ErrUnionParticipants
						}
					}
				}
				prior := map[string][2]int64{}
				for a, role := range rs {
					if a == world || a == boatWorld || role == nil {
						continue
					}
					prior[a] = [2]int64{role.Revision, role.Records}
				}
				run := func(c *storage.Role) (any, error) {
					participants := map[string]*storage.Role{}
					for k, v := range rs {
						participants[k] = v
					}
					participants[c.Account] = c
					result, n, runErr := m.Context.Engine.LocalFourSeaWithNotices(rs[world], rs[boatWorld], c, participants, op, args)
					notices = n
					return result, runErr
				}
				if op == "enterAct" || op == "getUserInfo" || op == "getEnemyId" || op == "logBattleGround" || op == "logPerson" || op == "logMemberHelp" {
					data, er = run(r)
				} else {
					data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "fourSea."+op, args, run)
				}
				if er != nil {
					return er
				}
				dirty = nil
				for a, role := range rs {
					if a == world || a == boatWorld || role == nil {
						continue
					}
					prev := prior[a]
					if role.Revision == prev[0] && role.Records == prev[1] {
						continue
					}
					if er = m.Context.Engine.Sync(role); er != nil {
						return er
					}
					dirty = append(dirty, a)
				}
				return nil
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return bad(err.Error())
				}
				if errors.Is(err, gameplay.ErrUnionParticipants) {
					return bad("fourSea members changed")
				}
				return message.Result{}, err
			}
			for _, a := range dirty {
				m.Context.MarkChanged(a)
			}
			changed, err := rs[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			player, err := m.Context.Engine.FourSeaLocalPlayerData(rs[s.Account], rs[world])
			if err != nil {
				return message.Result{}, err
			}
			for _, n := range notices {
				m.Context.Enqueue(n.Account, proto.Push{Sequence: -3, OpCode: n.Opcode, Data: n.Data})
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}, Pushes: []proto.Push{{Sequence: -3, OpCode: 1009, Data: map[string]any{"activityId": int64(866), "playerData": player}}}}, nil
		})
	}
}
