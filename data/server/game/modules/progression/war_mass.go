package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWarMass(reg *message.Registry, world string) {
	for _, op := range []string{"enter", "ping", "settleBuild"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{}
			if op == "ping" {
				fields = []string{"cityList"}
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid war map request")}, nil
			}
			if op == "ping" {
				ids, er := integers(obj["cityList"])
				if er != nil || len(ids) > 1000 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid war map cities")}, nil
				}
				for _, id := range ids {
					if m.Context.Engine.Config.Get("WarCity", id) == nil {
						return message.Result{Response: proto.Refuse(q.Sequence, "unknown war city")}, nil
					}
				}
			}
			return m.warMassMutate(s, q, world, op, nil)
		})
	}
	for _, op := range []string{"getEventList", "getMassInfoList", "getMemInfoList", "begin", "join", "invite", "delInvite"} {
		reg.Register("warGrab", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{}
			switch op {
			case "getMemInfoList":
				fields = []string{"massIds"}
			case "begin":
				fields = []string{"massId", "timeIdx", "soldier", "pathList", "count"}
			case "join":
				fields = []string{"massId", "soldier", "pathList", "count"}
			case "invite":
				fields = []string{"massId", "roleIdL"}
			case "delInvite":
				fields = []string{"massId"}
			}
			obj, err := egyptRequest(q, fields...)
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid mass request")}, nil
			}
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for k, v := range obj {
				if k == "pathList" || k == "massIds" || k == "roleIdL" {
					ints, er := integers(v)
					if er != nil || len(ints) > 200 {
						return bad()
					}
					list := []any{}
					seen := map[int64]bool{}
					for _, n := range ints {
						if n <= 0 || n > 9007199254740991 || seen[n] {
							return bad()
						}
						seen[n] = true
						list = append(list, n)
					}
					args[k] = list
				} else {
					n, ok := message.Integer(v)
					if !ok || n < 0 || n > 9007199254740991 {
						return bad()
					}
					args[k] = n
				}
			}
			return m.warMassMutate(s, q, world, op, args)
		})
	}
	reg.Register("war", "summon", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := egyptRequest(q, "summonList")
		bad := func() (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid summon request")}, nil
		}
		if err != nil {
			return bad()
		}
		list, ok := obj["summonList"].([]any)
		if !ok || len(list) == 0 || len(list) > 4 {
			return bad()
		}
		clean := []any{}
		for _, raw := range list {
			x, er := message.Object(raw)
			if er != nil || len(x) != 2 {
				return bad()
			}
			kind, kok := message.Integer(x["soldierType"])
			count, cok := message.Integer(x["count"])
			if !kok || !cok || kind < 1 || kind > 4 || count < 1 || count > 9007199254740991 {
				return bad()
			}
			clean = append(clean, map[string]any{"soldierType": kind, "count": count})
		}
		var teams []any
		result, err := m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if er := m.Context.Engine.WarSummon(r, clean); er != nil {
				return nil, er
			}
			// Capture committed home counts in the same transaction as the debit.
			// Do not overwrite other deployed kinds with an idle snapshot.
			for _, raw := range clean {
				teams = append(teams, gameplay.WarHomeTeamView(r, raw.(map[string]any)["soldierType"].(int64)))
			}
			return nil, nil
		})
		if err == nil && result.Response.Code == nil && len(teams) > 0 {
			result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 80090101, Data: teams})
		}
		return result, err
	})
}

func (m *Module) warMassMutate(s *message.Session, q proto.Request, world, op string, args gameconfig.Row) (message.Result, error) {
	initial := func() *storage.Role {
		return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
	}
	shared, err := m.Context.Store.LoadOrCreate(world, initial)
	if err != nil {
		return message.Result{}, err
	}
	accounts, err := gameplay.WarAssaultParticipants(shared)
	if err != nil {
		return message.Result{}, err
	}
	inits := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	for _, acc := range accounts {
		if _, ok := inits[acc]; !ok {
			inits[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
		}
	}
	var out any
	var before map[int64]bool
	var unionID int64
	var ownersBefore map[int64]int64
	var cityViews, defenderViews []any
	var siegeCompleted bool
	var previousRound int64
	var personalFinished []*gameplay.WarPersonalFinishPush
	var fieldFinished []*gameplay.WarFieldResultPush
	var robberFinished []*gameplay.WarRobberResultPush
	var collectChanged []int64
	var collectNotices map[string][]any
	var collectTeamAccounts []string
	var killEvents []gameplay.WarKillEvent
	roles, err := m.Context.Store.TransactionMany(inits, func(roles map[string]*storage.Role) error {
		killCursor, er := gameplay.WarKillCursor(roles[world])
		if er != nil {
			return er
		}
		actor := roles[s.Account]
		previousRound = gameplay.Get(actor, 63041)
		if actor.ID != s.RoleID {
			return gameplay.Deny("mass owner mismatch")
		}
		need, er := gameplay.WarAssaultParticipants(roles[world])
		if er != nil {
			return er
		}
		for _, acc := range need {
			if roles[acc] == nil {
				return gameplay.ErrUnionParticipants
			}
		}
		unions, er := gameplay.ReadUnions(roles[world])
		if er != nil {
			return er
		}
		guild := unions.ForRole(actor.ID)
		if guild == nil {
			return gameplay.Deny("actual union membership required")
		}
		unionID = guild.ID
		if er = m.Context.Engine.WarWorldClockSync(roles[world], roles); er != nil {
			return er
		}
		for acc, r := range roles {
			if acc == world {
				continue
			}
			if er = m.Context.Engine.Sync(r); er != nil {
				return er
			}
			if er = m.Context.Engine.WarFoundationSync(r); er != nil {
				return er
			}
		}
		collectBefore, er := gameplay.WarPublicCollectState(roles[world])
		if er != nil {
			return er
		}
		collectTeamsBefore, er := gameplay.WarPublicCollectTeamState(roles[world])
		if er != nil {
			return er
		}
		if er = m.Context.Engine.WarPublicCollectSync(roles[world], actor, roles); er != nil {
			return er
		}
		if err := m.Context.Engine.WarPersonalSync(actor, false); err != nil {
			return err
		}
		before, er = gameplay.WarMassCompleted(roles[world])
		if er != nil {
			return er
		}
		beforeCities, _, er := m.Context.Engine.WarTerritoryProject(roles[world], actor, roles)
		if er != nil {
			return er
		}
		ownersBefore = map[int64]int64{}
		for _, raw := range beforeCities {
			city := raw.(map[string]any)
			ownersBefore[city["cityTid"].(int64)] = city["unionId"].(int64)
		}
		siegeBefore, er := gameplay.WarAssaultWorldCompleted(roles)
		if er != nil {
			return er
		}
		if er = m.Context.Engine.WarAssaultSettle(roles[world], actor, roles); er != nil {
			return er
		}
		if er = m.Context.Engine.WarOfficialSync(roles[world], actor, roles); er != nil {
			return er
		}
		if op == "collect-info" {
			out, er = gameplay.WarPublicCollectInfo(roles[world], actor, args.N("id"))
		} else if op == "personal-dispatch" && args.N("fightType") == 4 {
			if er = m.Context.Engine.WarUnionQualification(guild); er != nil {
				return er
			}
			if gameplay.Get(actor, 16042) != 12 {
				return gameplay.Deny("collection outside active stage")
			}
			out, er = m.Context.Engine.WarPublicCollectDispatch(roles[world], actor, roles, args)
		} else if op == "personal-callback" && args.N("fightType") == 4 {
			out, er = m.Context.Engine.WarPublicCollectRecall(roles[world], actor, roles, args.N("soldierType"))
		} else if op == "personal-dispatch" || op == "personal-settle" || op == "personal-callback" {
			if op == "personal-dispatch" {
				if er = m.Context.Engine.WarUnionQualification(guild); er != nil {
					return er
				}
				if gameplay.Get(actor, 16042) != 12 {
					return gameplay.Deny("personal events outside active stage")
				}
			}
			out, er = m.Context.Engine.WarPersonalCommand(actor, op, args)
		} else if op == "settleBuild" {
			_, _, er = m.Context.Engine.WarTerritoryProject(roles[world], actor, roles)
			if er == nil {
				out, er = m.Context.Engine.WarSettleBuild(roles[world], actor)
			}
		} else if op == "dispatch" {
			out, er = m.Context.Engine.WarAssaultDispatch(roles[world], actor, roles, args)
		} else if op == "recallTeam" {
			var found bool
			out, found, er = m.Context.Engine.WarAssaultRecall(roles[world], actor, roles, args.N("tid"))
			if er == nil && !found {
				out, er = m.Context.Engine.WarMovementCommand(roles[world], actor, roles, op, args)
			}
		} else if op == "homeDefend" || op == "defend" || op == "recallTeam" {
			out, er = m.Context.Engine.WarMovementCommand(roles[world], actor, roles, op, args)
		} else {
			out, er = m.Context.Engine.WarMassCommand(roles[world], actor, roles, op, args)
		}
		if er != nil {
			return er
		}
		cityViews, defenderViews, er = m.Context.Engine.WarTerritoryProject(roles[world], actor, roles)
		if er != nil {
			return er
		}
		siegeAfter, er := gameplay.WarAssaultWorldCompleted(roles)
		if er != nil {
			return er
		}
		for id := range siegeAfter {
			if !siegeBefore[id] {
				siegeCompleted = true
			}
		}
		for acc, r := range roles {
			if acc != world {
				if er = m.Context.Engine.Sync(r); er != nil {
					return er
				}
			}
		}
		collectChanged, er = gameplay.WarPublicCollectChanges(roles[world], collectBefore)
		if er != nil {
			return er
		}
		collectNotices, er = gameplay.WarPublicCollectNotices(roles[world])
		if er != nil {
			return er
		}
		pvp, pe := gameplay.WarOrderBattleNotices(roles[world])
		if pe != nil {
			return pe
		}
		if collectNotices == nil {
			collectNotices = map[string][]any{}
		}
		for acc, list := range pvp {
			collectNotices[acc] = append(collectNotices[acc], list...)
		}
		collectTeamAccounts, er = gameplay.WarPublicCollectTeamChanges(roles[world], collectTeamsBefore)
		if er != nil {
			return er
		}
		robberFinished, er = gameplay.WarRobberNotices(actor)
		if er != nil {
			return er
		}
		fieldFinished, er = gameplay.WarFieldNotices(actor)
		if er != nil {
			return er
		}
		personalFinished, er = m.Context.Engine.WarPersonalFinishNotices(actor)
		if er != nil {
			return er
		}
		killEvents, er = gameplay.WarKillEventsAfter(roles[world], killCursor)
		return er
	})
	if err != nil {
		if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	if len(collectChanged) > 0 {
		for acc := range roles {
			if acc != world {
				m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 800900551, Data: &gameplay.WarPublicCollectPush{World: world, IDs: collectChanged}})
			}
		}
	}
	if len(killEvents) > 0 {
		for acc, r := range roles {
			if acc == world {
				continue
			}
			push := &gameplay.WarKillPush{Account: acc, World: world, Union: gameplay.Get(r, 1052), Events: killEvents}
			code, _, er := push.Refresh(r)
			if er != nil {
				return message.Result{}, er
			}
			if code != 0 {
				m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: code, Data: push})
			}
		}
	}
	for acc, notices := range collectNotices {
		for _, v := range notices {
			m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090108, Data: v})
		}
	}
	for _, acc := range collectTeamAccounts {
		m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090101, Data: &gameplay.WarPublicCollectTeamPush{World: world}})
	}
	dt, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	notices, err := gameplay.WarMassDeliveries(roles[world], before, unionID)
	if err != nil {
		return message.Result{}, err
	}
	for acc := range roles {
		if acc != world {
			m.Context.MarkChanged(acc)
			m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090106, Data: &gameplay.WarOrderPush{World: world, Round: gameplay.Get(roles[acc], 63041)}})
			m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090101, Data: &gameplay.WarOrderTeamPush{Account: acc}})
		}
	}
	completed := siegeCompleted
	for _, notice := range notices {
		if notice.OpCode == 20130104 {
			completed = true
			break
		}
	}
	if completed {
		honorNotices, er := m.Context.Engine.UnionHonorNotices(roles[world], nil)
		if er != nil {
			return message.Result{}, er
		}
		for _, notice := range honorNotices {
			m.Context.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: int(notice.OpCode), Data: notice.Data})
		}
	}
	for _, notice := range notices {
		data := notice.Data
		if notice.OpCode == 80090253 {
			v := notice.Data.(map[string]any)
			data = &gameplay.WarMassPush{World: world, MassID: gameconfig.Number(v["massId"])}
		}
		if notice.OpCode == 80090254 {
			data = &gameplay.WarMassPush{World: world, MassID: notice.Data.(int64)}
		}
		if notice.OpCode == 611951 {
			v := notice.Data.(map[string]any)
			gifts := v["giftList"].([]any)
			gift := gifts[0].(map[string]any)
			data = &gameplay.UnionSharePush{World: world, GiftID: gameconfig.Number(gift["giftId"]), FullView: true}
		}
		m.Context.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: notice.OpCode, Data: data})
	}
	teamViews, err := gameplay.WarMovementSnapshot(roles[s.Account])
	if err != nil {
		return message.Result{}, err
	}
	attacks, err := gameplay.WarAssaultTeams(roles[s.Account])
	if err != nil {
		return message.Result{}, err
	}
	teamViews = append(teamViews, attacks...)
	personal, err := gameplay.WarPersonalArmySnapshot(roles[s.Account])
	if err != nil {
		return message.Result{}, err
	}
	teamViews = append(teamViews, personal...)
	collectors, err := gameplay.WarPersonalCollectSnapshot(roles[s.Account])
	if err != nil {
		return message.Result{}, err
	}
	teamViews = append(teamViews, collectors...)
	teamViews = append(teamViews, gameplay.WarPublicCollectTeams(roles[world], roles[s.Account])...)
	fieldTeams, err := gameplay.WarFieldTeams(roles[s.Account])
	if err != nil {
		return message.Result{}, err
	}
	teamViews = append(teamViews, fieldTeams...)
	robberTeams, err := gameplay.WarRobberTeams(roles[s.Account])
	if err != nil {
		return message.Result{}, err
	}
	teamViews = append(teamViews, robberTeams...)
	teamViews = m.Context.Engine.WarCompleteHomeTeams(roles[s.Account], teamViews)
	result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}
	result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 80090106, Data: gameplay.WarOrderViews(roles[world], gameplay.Get(roles[s.Account], 63041))})
	if len(teamViews) > 0 {
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 80090101, Data: teamViews})
	}
	changes := []any{}
	for _, raw := range cityViews {
		city := raw.(map[string]any)
		id, owner := city["cityTid"].(int64), city["unionId"].(int64)
		if ownersBefore[id] != owner {
			changes = append(changes, city)
		}
	}
	if previousRound != gameplay.Get(roles[s.Account], 63041) {
		changes = cityViews
	}
	if len(changes) > 0 {
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 80090107, Data: changes})
	}
	if len(attacks) > 0 || len(changes) > 0 {
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 80090110, Data: defenderViews})
	}
	for _, notice := range robberFinished {
		m.Context.Enqueue(s.Account, proto.Push{Sequence: -3, OpCode: 80090108, Data: notice})
	}
	for _, notice := range fieldFinished {
		m.Context.Enqueue(s.Account, proto.Push{Sequence: -3, OpCode: 80090108, Data: notice})
	}
	for _, notice := range personalFinished {
		m.Context.Enqueue(s.Account, proto.Push{Sequence: -3, OpCode: 800900552, Data: notice})
	}
	m.Context.Enqueue(s.Account, proto.Push{Sequence: -3, OpCode: 800900550, Data: &gameplay.WarPersonalPush{Account: s.Account}})
	return result, nil
}
