package progression

import (
	"encoding/json"
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTeamWestLandTeam(reg *message.Registry) {
	m.registerTeamWestLandTeamWorld(reg, "")
}
func (m *Module) registerTeamWestLandTeamWorld(reg *message.Registry, testWorld string) {
	for _, op := range []string{"enter", "teamList", "teamSearch", "teamDetail", "teamCreate", "teamApply", "teamCancelApply", "teamApplyList", "teamApplyVerify", "teamKickOut", "teamLeave", "teamDissolve", "exploreEnter", "chapterDetail", "movePoint", "explorePoint", "goNextChapter", "catchUpChapter", "attackMonster", "assistList", "assistAttack", "assistReward", "teamFundActivateRewardClaim"} {
		reg.Register("teamWestLand", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("teamWestLand authentication required")
			}
			obj, err := message.Object(q.Data)
			if err != nil {
				return bad("invalid teamWestLand object")
			}
			fields := []string{"activityId"}
			switch op {
			case "chapterDetail", "goNextChapter":
				fields = append(fields, "chapterId")
			case "movePoint", "explorePoint", "attackMonster", "assistAttack", "assistReward":
				fields = append(fields, "chapterId", "pointId")
			case "teamCreate":
				fields = append(fields, "teamName")
			case "teamList":
				fields = append(fields, "filterSameServer", "filterSameUnion", "page")
			case "teamSearch", "teamDetail", "teamApply", "teamCancelApply":
				fields = append(fields, "teamNo")
			case "teamApplyVerify":
				fields = append(fields, "teamNo", "userIds", "approved")
			case "teamKickOut":
				fields = append(fields, "userId")
			}
			if len(obj) != len(fields) {
				return bad("unexpected teamWestLand fields")
			}
			args := gameconfig.Row{}
			for _, key := range fields {
				raw, exists := obj[key]
				if !exists {
					return bad("missing teamWestLand field")
				}
				switch key {
				case "teamName":
					v, ok := raw.(string)
					if !ok {
						return bad("invalid teamWestLand name")
					}
					args[key] = v
				case "filterSameServer", "filterSameUnion", "approved":
					v, ok := raw.(bool)
					if !ok {
						return bad("invalid teamWestLand flag")
					}
					args[key] = v
				case "userIds":
					v, er := integers(raw)
					if er != nil || len(v) == 0 || len(v) > 1000 {
						return bad("invalid teamWestLand users")
					}
					for _, id := range v {
						if id <= 0 || id > 9007199254740991 {
							return bad("invalid teamWestLand user")
						}
					}
					args[key] = v
				default:
					v, ok := message.Integer(raw)
					if !ok || v < 0 || v > 9007199254740991 || v == 0 && key != "page" {
						return bad("invalid teamWestLand integer")
					}
					args[key] = v
				}
			}
			if args.N("activityId") != gameplay.TeamWestLandActivityID {
				return bad("wrong teamWestLand activity")
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			if actor.ID != s.RoleID || gameplay.Get(actor, 1061) <= 0 {
				return bad("teamWestLand role mismatch")
			}
			world := testWorld
			if world == "" {
				world = fmt.Sprintf("\x00system/team-west-land/867/%d", gameplay.Get(actor, 1061))
			}
			exploration := op == "exploreEnter" || op == "chapterDetail" || op == "movePoint" || op == "explorePoint" || op == "goNextChapter" || op == "catchUpChapter" || op == "attackMonster" || op == "assistList" || op == "assistAttack" || op == "assistReward" || op == "teamFundActivateRewardClaim"
			mutation := op != "enter" && op != "teamList" && op != "teamSearch" && op != "teamDetail" && op != "teamApplyList" && op != "exploreEnter" && op != "chapterDetail" && op != "assistList"
			var nonce string
			if mutation {
				var stale bool
				nonce, stale, err = limitedActivityRequest(s, m.Context.Engine, q.Sequence)
				if err != nil {
					return message.Result{}, err
				}
				if stale {
					return bad("stale teamWestLand request")
				}
			}
			var data any
			notices := map[string]*gameplay.TeamWestLandTeamPush{}
			exploreNotices := map[string]*gameplay.TeamWestLandExplorePush{}
			initial := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
				return &storage.Role{ID: 9000000000867, Account: world, Attributes: map[string]any{}}
			}}
			noticeScope := ""
			if op == "explorePoint" || op == "goNextChapter" {
				noticeScope, err = m.Context.Engine.ChatScope(actor, "1005-867")
				if err != nil {
					if gameplay.IsRefusal(err) {
						return bad(err.Error())
					}
					return message.Result{}, err
				}
				initial[noticeScope] = func() *storage.Role { return gameplay.ChatInitial(noticeScope) }
			}
			if op == "teamFundActivateRewardClaim" || op == "enter" {
				w, er := m.Context.Store.LoadOrCreate(world, initial[world])
				if er != nil {
					return message.Result{}, er
				}
				var state gameplay.TeamWestLandExploreState
				if len(w.Data[gameplay.TeamWestLandWorldKey]) > 0 {
					if er = json.Unmarshal(w.Data[gameplay.TeamWestLandWorldKey], &state); er != nil {
						return message.Result{}, er
					}
				}
				if u := state.Users[s.RoleID]; u != nil && u.Account == s.Account {
					if team := state.Teams[u.Team]; team != nil {
						for _, account := range team.Members {
							account := account
							initial[account] = func() *storage.Role { return m.Context.Initialize(account) }
						}
					}
				}
			}
			rows, err := m.Context.Store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
				r := rs[s.Account]
				if r.ID != s.RoleID || gameplay.Get(r, 1061) != gameplay.Get(actor, 1061) {
					return gameplay.Deny("teamWestLand role changed")
				}
				if testWorld == "" {
					if er := m.Context.Engine.EnsureTeamWestLandLocalRules(rs[world]); er != nil {
						return er
					}
				}
				rules, er := gameplay.TeamWestLandBoundTeamRules(rs[world])
				if er != nil {
					return er
				}
				before := append([]byte(nil), rs[world].Data[gameplay.TeamWestLandWorldKey]...)
				run := func(c *storage.Role) (any, error) {
					if op == "teamFundActivateRewardClaim" {
						return m.Context.Engine.TeamWestLandFundClaim(rs[world], c, rs, rules)
					}
					if exploration {
						if noticeScope != "" {
							return m.Context.Engine.TeamWestLandExploreCommand(rs[world], c, rules, op, args, rs[noticeScope])
						}
						return m.Context.Engine.TeamWestLandExploreCommand(rs[world], c, rules, op, args)
					}
					return m.Context.Engine.TeamWestLandTeamCommand(rs[world], c, rules, op, args)
				}
				if mutation {
					data, er = m.Context.Engine.LimitedReceipt(r, nonce, q.Sequence, "teamWestLand."+op, obj, run)
				} else {
					data, er = run(r)
				}
				if er != nil {
					return er
				}
				if er = m.Context.Engine.TeamWestLandTaskProject(rs[world], r); er != nil {
					return er
				}
				if op == "enter" {
					state, stateErr := m.Context.Engine.TeamWestLandFundState(rs[world], r, rs, rules)
					if stateErr != nil {
						return stateErr
					}
					data.(map[string]any)["teamFundActivateReward"] = state
				}
				if mutation && !exploration {
					notices, er = gameplay.TeamWestLandTeamNotifications(rs[world], before, op, args)
				}
				if mutation && exploration {
					exploreNotices, er = gameplay.TeamWestLandExploreNotifications(rs[world], r.ID, args.N("chapterId"), args.N("pointId"))
				}
				return er
			})
			if gameplay.IsRefusal(err) {
				return bad(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			changed, err := rows[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			for account, n := range notices {
				m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2770013, Data: n})
			}
			for account, n := range exploreNotices {
				m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2770034, Data: n})
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
		})
	}
}
