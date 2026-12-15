package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSkyBattleFight(reg *message.Registry, world string) {
	for _, op := range []string{"fight", "battleReport", "getFeaturedReport", "markBattleReportRead"} {
		op := op
		reg.Register("skyBattle", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			switch op {
			case "fight":
				fields = append(fields, "targetTeamId")
			case "getFeaturedReport":
				fields = append(fields, "zoneId", "timeId")
			case "markBattleReportRead":
				fields = append(fields, "reportTimes", "markAll")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sky battle combat request")}, nil
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for _, f := range fields {
				if f == "reportTimes" || f == "markAll" {
					continue
				}
				n, ok := message.Integer(obj[f])
				if !ok || n < 0 || n > 9007199254740991 {
					return bad()
				}
				args[f] = n
			}
			var times []int64
			var all bool
			if op == "markBattleReportRead" {
				var ok bool
				all, ok = obj["markAll"].(bool)
				if !ok {
					return bad()
				}
				raw, ok := obj["reportTimes"].([]any)
				if !ok || len(raw) > 200 {
					return bad()
				}
				for _, v := range raw {
					n, ok := message.Integer(v)
					if !ok || n < 0 {
						return bad()
					}
					times = append(times, n)
				}
			}
			maker := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			makers := map[string]func() *storage.Role{world: maker, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			if op == "fight" {
				var participants map[string]int64
				_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					var er error
					participants, er = m.Context.Engine.SkyBattleFightAccounts(rs[world], rs[s.Account], args.N("targetTeamId"))
					return er
				})
				if err == nil {
					for account := range participants {
						acc := account
						makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
					}
				}
			}
			var out, notice any
			var period int64
			recipients := map[string]int64{}
			var accounts map[string]int64
			if err == nil {
				_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("sky battle role mismatch")
					}
					var er error
					if op == "fight" {
						out, accounts, notice, er = m.Context.Engine.SkyBattleFight(rs[world], rs[s.Account], rs, args.N("activityId"), args.N("targetTeamId"))
					} else {
						out, er = m.Context.Engine.SkyBattleReports(rs[world], rs[s.Account], op, args, times, all)
					}
					if er == nil && op == "fight" {
						period, er = m.Context.Engine.SkyBattleCombatPeriod(rs[world])
						if er != nil {
							return er
						}
						for acc := range accounts {
							recipients[acc], er = m.Context.Engine.SkyBattleCombatRecipient(rs[world], acc)
							if er != nil {
								return er
							}
						}
					}
					return er
				})
			}
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			for account, floor := range accounts {
				m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2760121, Data: &gameplay.SkyBattleFightNotice{Engine: m.Context.Engine, World: world, Recipient: recipients[account], Period: period, Room: gameconfig.Number(notice.(map[string]any)["roomId"]), Stamp: gameconfig.Number(notice.(map[string]any)["time"])}})

				data := notice.(map[string]any)
				oldFloor := gameconfig.Number(data["previousFloor"])
				for _, key := range []string{"attackTeam", "defendTeam"} {
					view := data[key].(map[string]any)
					if gameconfig.Number(view["floor"]) != oldFloor {
						subject := gameconfig.Number(view["teamBaseInfo"].(map[string]any)["teamId"])
						for _, kind := range []int64{2, 1} {
							m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2760125, Data: &gameplay.SkyBattleFightNotice{Engine: m.Context.Engine, World: world, Recipient: recipients[account], Period: period, Room: gameconfig.Number(data["roomId"]), Subject: subject, PreviousFloor: oldFloor, SyncKind: kind}})
						}
					}
				}
				if floor > 0 {
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 2760126, Data: &gameplay.SkyBattleFightNotice{Engine: m.Context.Engine, World: world, Recipient: recipients[account], Period: period, Room: gameconfig.Number(notice.(map[string]any)["roomId"]), Floor: floor}})
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
		})
	}
}
