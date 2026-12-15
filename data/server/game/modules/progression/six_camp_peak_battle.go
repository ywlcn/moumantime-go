package progression

import (
	"bytes"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) sixCampPeakBattleRequest(world string, s *message.Session, q proto.Request, op string, args gameconfig.Row) (message.Result, error) {
	maker := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	shared, err := m.Context.Store.LoadOrCreate(world, maker)
	if err != nil {
		return message.Result{}, err
	}
	accounts, err := m.Context.Engine.SixCampPeakTileAccounts(shared)
	if err != nil {
		return message.Result{}, err
	}
	makers := map[string]func() *storage.Role{world: maker, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	for _, a := range accounts {
		if a != world {
			makers[a] = func() *storage.Role { return m.Context.Initialize(a) }
		}
	}
	if op == "peakMemberList" || op == "peakMemberRank" || op == "peakRankList" || op == "peakRankState" || op == "peakRankClaim" {
		leaders, er := m.Context.Engine.SixCampPeakRankAccounts(shared)
		if er != nil {
			return message.Result{}, er
		}
		for _, a := range leaders {
			if a != world {
				makers[a] = func() *storage.Role { return m.Context.Initialize(a) }
			}
		}
	}
	changed := map[string]bool{}
	var data any
	mapChanged := false
	var broadcastCursor int64
	roles, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var cursorErr error
		broadcastCursor, cursorErr = gameplay.SixCampBroadcastCursor(rs[world])
		if cursorErr != nil {
			return cursorErr
		}
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("peak role owner mismatch")
		}
		players := map[string]*storage.Role{}
		for a, r := range rs {
			if a != world {
				players[a] = r
			}
		}
		before := map[string][]byte{}
		for a, r := range players {
			before[a] = append([]byte{}, r.Data["six-camp-peak:military"]...)
		}
		oldWorld := append([]byte{}, rs[world].Data["six-camp-peak:map"]...)
		if er := m.Context.Engine.SixCampPeakBattleClock(rs[world], players); er != nil {
			return er
		}
		var er error
		switch op {
		case "peakHunt":
			data, er = m.Context.Engine.SixCampPeakHuntScore(rs[world], rs[s.Account], args)
		case "playerBaseData":
			data, er = m.Context.Engine.SixCampPeakBootstrap(rs[world], rs[s.Account], op, args)
			if er == nil {
				er = m.Context.Engine.SixCampPeakLandingData(rs[world], rs[s.Account], data)
			}
		case "getImperialRecord":
			data, er = m.Context.Engine.SixCampPeakBootstrap(rs[world], rs[s.Account], op, args)
		case "getGuessData", "guessSelect", "getGuessReward", "playerGuessDetail":
			data, er = m.Context.Engine.SixCampPeakGuessCommand(rs[world], rs[s.Account], op, args)
		case "peakKingRankState", "peakKingClaim":
			data, er = m.Context.Engine.SixCampPeakKingRank(rs[world], rs[s.Account], op, args)
		case "peakWorship":
			data, er = m.Context.Engine.SixCampPeakWorship(rs[world], rs[s.Account], players, args)
			if er == nil {
				emperor := data.(map[string]any)["worshipPlayerId"].(int64)
				for a, r := range players {
					if r.ID == emperor || a == s.Account {
						changed[a] = true
					}
				}
			}
		case "peakRankState", "peakRankClaim":
			data, er = m.Context.Engine.SixCampPeakRankReward(rs[world], rs[s.Account], players, op, args)
		case "peakautoUseItem", "peakbackAutoUseItem", "peakgetUseItemRecord":
			data, er = m.Context.Engine.SixCampPeakAutoItems(rs[world], rs[s.Account], op[4:], args)
			if er == nil {
				changed[s.Account] = true
			}
		case "peakautoSpeedUp", "peakbackAutoSpeedUp", "peakgetSpeedUpRecord":
			data, er = m.Context.Engine.SixCampPeakAutoSpeed(rs[world], rs[s.Account], op[4:], args)
			if er == nil {
				changed[s.Account] = true
			}
		case "peakUnionTile":
			data, er = m.Context.Engine.SixCampPeakUnionTile(rs[world], rs[s.Account], args)
		case "peakMemberList":
			data, er = m.Context.Engine.SixCampPeakMemberList(rs[world], rs[s.Account], players, args)
		case "peakMemberRank":
			data, er = m.Context.Engine.SixCampPeakMemberRank(rs[world], rs[s.Account], players, args)
		case "peakRankList":
			data, er = m.Context.Engine.SixCampPeakRankList(rs[world], rs[s.Account], players, args)
		case "peaksetCommander", "peaksetStrategicObj":
			data, er = m.Context.Engine.SixCampPeakCommandApply(rs[world], rs[s.Account], op[4:], args)
		case "peakSetPre":
			data, er = m.Context.Engine.SixCampPeakSetPre(rs[world], rs[s.Account], args)
		case "getRecordData":
			data, er = m.Context.Engine.SixCampPeakRecordData(rs[world], rs[s.Account], args)
		case "backHome":
			data, er = m.Context.Engine.SixCampPeakBackHome(rs[world], rs[s.Account], args)
		case "setAutoSummon", "setAutoMove":
			data, er = m.Context.Engine.SixCampPeakAutomatic(rs[world], rs[s.Account], op, args)
		case "move", "speedUp":
			data, er = m.Context.Engine.SixCampPeakMove(rs[world], rs[s.Account], op, args)
		case "getTileInfo", "getTileDetail", "tileTeamCount":
			list := []*storage.Role{}
			for a, r := range players {
				if a != s.Account {
					list = append(list, r)
				}
			}
			data, er = m.Context.Engine.SixCampPeakTileQuery(rs[world], rs[s.Account], list, op, args)
		case "getSelfReport", "getCityReport":
			data, er = m.Context.Engine.SixCampPeakReports(rs[world], rs[s.Account], op, args)
		case "fight":
			data, er = m.Context.Engine.SixCampPeakFight(rs[world], rs[s.Account], args)
		default:
			data, er = m.Context.Engine.SixCampPeakMapCommand(rs[world], rs[s.Account], players, op, args)
		}
		if er != nil {
			return er
		}
		if er = m.Context.Engine.SixCampPeakBattleClock(rs[world], players); er != nil {
			return er
		}
		for a, old := range before {
			if !bytes.Equal(old, rs[a].Data["six-camp-peak:military"]) {
				changed[a] = true
			}
		}
		mapChanged = !bytes.Equal(oldWorld, rs[world].Data["six-camp-peak:map"])
		return nil
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	for a := range changed {
		m.Context.MarkChanged(a)
		if err = m.sixCampPeakQueueMarches(roles[world], roles[a].ID, world); err != nil {
			return message.Result{}, err
		}
	}
	for account, role := range roles {
		if account == world {
			continue
		}
		notices, er := gameplay.SixCampCapturePushes(roles[world], role.ID, broadcastCursor, world)
		if er != nil {
			return message.Result{}, er
		}
		for _, notice := range notices {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 10230005, SixCampActivityID: 815, Data: notice})
		}
	}
	if mapChanged {
		notices, er := m.Context.Engine.SixCampPeakBattleNotifications(roles[world], world)
		if er != nil {
			return message.Result{}, er
		}
		for _, n := range notices {
			m.Context.Enqueue(n.Account, proto.Push{Sequence: -3, OpCode: n.OpCode, SixCampActivityID: 815, Data: n.Data})
		}
	}
	dt, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
}
