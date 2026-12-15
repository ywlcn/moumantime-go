package gameplay

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const BudoLocalKey = "budo:local-tournament:864"

type BudoLocalPlayer struct {
	ID, Power, Branch, Score, Worship int64
	Account, Name                     string
	Team                              battle.Team
	Battles                           int64
	Reports                           []BudoReport
}
type BudoLocalMatch struct {
	Branch, Round, Index, Left, Right, Winner, End int64
	Replay                                         string
}
type BudoLocalTournament struct {
	Forecasts                            map[string]map[int64]*BudoLocalChoice
	Begin, End, ShowEnd, Server, Session int64
	Frozen                               bool
	Players                              map[int64]*BudoLocalPlayer
	Matches                              []BudoLocalMatch
	Replays                              map[string]battle.Result
}

func (e *Engine) budoLocalAdvance(world *storage.Role, p *BudoLocalTournament) error {
	if e.Sec() < p.Begin+86400 {
		return nil
	}
	if !p.Frozen {
		ids := make([]int64, 0, len(p.Players))
		for id := range p.Players {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			a, b := p.Players[ids[i]], p.Players[ids[j]]
			if a.Power == b.Power {
				return a.ID < b.ID
			}
			return a.Power > b.Power
		})
		for i, id := range ids {
			p.Players[id].Branch = int64(i/64 + 1)
		}
		for start := 0; start < len(ids); start += 64 {
			group := ids[start:min(start+64, len(ids))]
			slots := make([]int64, 64)
			for index, id := range group {
				slot := 0
				for bit := 0; bit < 6; bit++ {
					slot = (slot << 1) | ((index >> bit) & 1)
				}
				slots[slot] = id
			}
			// First pairs match strongest against weakest inside each power band.
			for j := 0; j < 32; j++ {
				p.Matches = append(p.Matches, BudoLocalMatch{Branch: int64(start/64 + 1), Round: 1, Index: int64(j), Left: slots[j], Right: slots[63-j], End: budoRoundEnd(p.Begin, 1)})
			}
		}
		p.Frozen = true
	}
	archive, err := readPrivate[BudoFightArchive](world, BudoFightArchiveKey)
	if err != nil {
		return err
	}
	archive.Server = p.Server
	if len(archive.Matches) > 0 && archive.Matches[0].CompletedAt < p.Begin {
		archive = BudoFightArchive{Server: p.Server}
	}
	if archive.Readers == nil {
		archive.Readers = map[int64]string{}
	}
	for id, player := range p.Players {
		archive.Readers[id] = player.Account
	}
	for round := int64(1); round <= 6; round++ {
		if e.Sec() < budoRoundEnd(p.Begin, round) {
			break
		}
		for i := range p.Matches {
			m := &p.Matches[i]
			if m.Round != round || m.Winner != 0 || m.Left == 0 && m.Right == 0 {
				continue
			}
			if m.Left == 0 {
				m.Winner = m.Right
				continue
			}
			if m.Right == 0 {
				m.Winner = m.Left
				continue
			}
			left, right := p.Players[m.Left], p.Players[m.Right]
			result, er := battle.Run(e.Config, left.Team, right.Team, p.Begin+m.Branch*1000+round*100+m.Index)
			if er != nil {
				return er
			}
			m.Winner = m.Right
			if result.Win {
				m.Winner = m.Left
			}
			hash := sha256.Sum256([]byte(fmt.Sprintf("budo/%d/%d/%d/%d/%d/%d/%s", p.Begin, m.Branch, m.Round, m.Index, m.Left, m.Right, result.Report)))
			result.ReportID = "local" + hex.EncodeToString(hash[:])
			m.Replay = result.ReportID
			p.Replays[result.ReportID] = result
			archive.Matches = append(archive.Matches, BudoArchivedMatch{Area: 1, Branch: m.Branch, Round: round, Session: m.Index + 1, CompletedAt: m.End, Detail: BudoFightDetail{LeftRole: m.Left, RightRole: m.Right, WinRole: m.Winner, ReportList: []BudoFightReport{{BeginTime: m.End - 3600, OverTime: m.End, WinRoleID: m.Winner, ReplayID: m.Replay}}}})
		}
		if round < 6 {
			generated := map[int64]bool{}
			for _, m := range p.Matches {
				if m.Round == round+1 {
					generated[m.Branch] = true
				}
			}
			branches := map[int64][]BudoLocalMatch{}
			for _, m := range p.Matches {
				if m.Round == round {
					branches[m.Branch] = append(branches[m.Branch], m)
				}
			}
			branchIDs := []int64{}
			for id := range branches {
				branchIDs = append(branchIDs, id)
			}
			sort.Slice(branchIDs, func(i, j int) bool { return branchIDs[i] < branchIDs[j] })
			for _, branch := range branchIDs {
				if generated[branch] {
					continue
				}
				rows := branches[branch]
				sort.Slice(rows, func(i, j int) bool { return rows[i].Index < rows[j].Index })
				for j := 0; j < len(rows); j += 2 {
					p.Matches = append(p.Matches, BudoLocalMatch{Branch: branch, Round: round + 1, Index: int64(j / 2), Left: rows[j].Winner, Right: rows[j+1].Winner, End: budoRoundEnd(p.Begin, round+1)})
				}
			}
		}
	}
	if err = writePrivate(world, BudoFightArchiveKey, archive); err != nil {
		return err
	}
	if e.Sec() >= budoRoundEnd(p.Begin, 6) {
		champions, er := readPrivate[BudoChampionsArchive](world, BudoChampionsKey)
		if er != nil {
			return er
		}
		champions.Server = p.Server
		if champions.Sessions == nil {
			champions.Sessions = map[int64]BudoChampionSession{}
		}
		session := BudoChampionSession{CompletedAt: budoRoundEnd(p.Begin, 6), Readers: archive.Readers, Champions: []BudoChampion{}}
		for _, m := range p.Matches {
			if m.Round == 6 && m.Winner > 0 {
				winner := p.Players[m.Winner]
				session.Champions = append(session.Champions, BudoChampion{AreaID: 1, BranchID: m.Branch, PlayerID: winner.ID, NickName: winner.Name, ServerID: p.Server})
			}
		}
		champions.Sessions[p.Session] = session
		if er = writePrivate(world, BudoChampionsKey, champions); er != nil {
			return er
		}
	}
	return nil
}

func (e *Engine) BudoLocal(world, r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != BudoActivityID || Get(r, Key(2004, 5070)) == 0 || Get(r, 1061) <= 0 || r.ID <= 0 || r.Account == "" {
		return nil, Deny("budo unavailable")
	}
	begin, end, show := e.activityPeriod()
	p, err := readPrivate[BudoLocalTournament](world, BudoLocalKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != begin {
		p = BudoLocalTournament{Begin: begin, End: end, ShowEnd: show, Server: Get(r, 1061), Session: begin / 86400, Players: map[int64]*BudoLocalPlayer{}, Replays: map[string]battle.Result{}}
	}
	if p.Server != Get(r, 1061) {
		return nil, Deny("budo server mismatch")
	}
	player := p.Players[r.ID]
	if player == nil {
		if op != "enter" || e.Sec() >= begin+86400 {
			return nil, Deny("budo registration closed")
		}
		team, er := e.FormationBattleTeam(r, 1)
		if er != nil {
			return nil, er
		}
		team.RoleID = r.ID
		team.Name = fmt.Sprint(r.Attributes["7001"])
		if team.Name == "" || team.Name == "<nil>" {
			team.Name = fmt.Sprintf("玩家%d", r.ID)
		}
		power := int64(0)
		for _, g := range team.Giants {
			power += g.Power
		}
		player = &BudoLocalPlayer{ID: r.ID, Power: power, Account: r.Account, Name: team.Name, Team: team, Branch: 1}
		p.Players[r.ID] = player
	}
	if player.Account != r.Account {
		return nil, Deny("budo player identity mismatch")
	}
	if err = e.budoLocalAdvance(world, &p); err != nil {
		return nil, err
	}
	if err = e.budoForecastSettle(world, &p); err != nil {
		return nil, err
	}
	branch := player.Branch
	if requested := args.N("branchId"); requested > 0 {
		branch = requested
	}
	if raw, ok := args["branchInfo"].(map[string]any); ok {
		if n := gameconfig.Row(raw).N("branchId"); n > 0 {
			branch = n
		}
	}
	branches := []any{}
	maxBranch := int64(1)
	for _, v := range p.Players {
		maxBranch = max(maxBranch, v.Branch)
	}
	for b := int64(1); b <= maxBranch; b++ {
		branches = append(branches, map[string]any{"areaId": 1, "branchId": b})
	}
	out := map[string]any{}
	switch op {
	case "eliminatorRank":
		stage := args.N("stage")
		if stage != 1 && stage != 2 {
			return nil, Deny("invalid budo ranking stage")
		}
		types := []int64{8, 16, 32, 64}
		if stage == 2 {
			types = []int64{1, 2, 4, 8}
		}
		groups := map[int64][]int64{}
		for _, kind := range types {
			groups[kind] = []int64{}
		}
		myType := int64(0)
		for id, v := range p.Players {
			if v.Branch != branch {
				continue
			}
			kind := int64(64)
			eligible := stage == 1
			for _, m := range p.Matches {
				if m.Branch != branch {
					continue
				}
				if stage == 1 && m.Round <= 3 && m.Winner == id {
					kind = min(kind, int64(64)>>m.Round)
				}
				if stage == 2 && m.Round >= 4 && (m.Left == id || m.Right == id) {
					if !eligible {
						kind = 8
						eligible = true
					}
					if m.Winner == id {
						kind = min(kind, int64(8)>>(m.Round-3))
					}
				}
			}
			if !eligible {
				continue
			}
			groups[kind] = append(groups[kind], id)
			if id == r.ID {
				myType = kind
			}
		}
		rows := []any{}
		for _, kind := range types {
			sort.Slice(groups[kind], func(i, j int) bool { return groups[kind][i] < groups[kind][j] })
			rows = append(rows, map[string]any{"type": kind, "list": groups[kind]})
		}
		out = map[string]any{"myType": myType, "rankInfo": rows}
	case "guessBase", "supportBase", "myGuess", "mySupport":
		data, forecastErr := e.budoForecastCommand(&p, r, op, args)
		if forecastErr != nil {
			return nil, forecastErr
		}
		out = data.(map[string]any)
	case "rank":
		ids := []int64{}
		for id, v := range p.Players {
			if v.Branch == branch {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool {
			a, b := p.Players[ids[i]], p.Players[ids[j]]
			if a.Score == b.Score {
				return a.ID < b.ID
			}
			return a.Score > b.Score
		})
		ranks := []any{}
		myRank := int64(0)
		for index, id := range ids {
			v := p.Players[id]
			rank := int64(index + 1)
			if id == r.ID {
				myRank = rank
			}
			ranks = append(ranks, map[string]any{"id": id, "playerId": id, "rank": rank, "score": v.Score})
		}
		out = map[string]any{"branchInfo": map[string]any{"areaId": 1, "branchId": branch}, "rankInfo": ranks, "myRank": myRank, "myScore": player.Score}
	case "enter":
		advance := int64(0)
		for _, m := range p.Matches {
			if m.Winner == r.ID {
				advance = max(advance, m.Round+1)
			}
		}
		out = map[string]any{"myBranch": map[string]any{"areaId": 1, "branchId": player.Branch}, "branchMsgList": branches, "formationIndex": 1, "worship": player.Worship > 0, "session": p.Session, "advanceCnt": advance}
	case "enterHero", "refreshMatch", "balance":
		targets := []any{}
		ids := []int64{}
		for id, v := range p.Players {
			if id != r.ID && v.Branch == player.Branch {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			v := p.Players[id]
			targets = append(targets, map[string]any{"playerId": id, "targetId": id, "power": v.Power, "score": v.Score, "addScore": 10, "loseScore": 5, "branchInfo": map[string]any{"areaId": 1, "branchId": v.Branch}})
			if len(targets) == 3 {
				break
			}
		}
		out = map[string]any{"power": player.Power, "myScore": player.Score, "myRank": 0, "quota": 64, "targetDataList": targets, "rewardData": NewAward()}
	case "battle":
		if player.Battles >= 15 {
			return nil, Deny("budo challenge purchase cap")
		}
		target := p.Players[args.N("targetId")]
		if e.Sec() >= begin+86400 || target == nil || target.ID == r.ID || target.Branch != player.Branch {
			return nil, Deny("budo target unavailable")
		}
		cost := args.N("costNum")
		if player.Battles >= 5 {
			if cost != 10 {
				return nil, Deny("budo challenge cost mismatch")
			}
			if err = Spend(r, 101000, 10); err != nil {
				return nil, err
			}
		} else if cost != 0 {
			return nil, Deny("budo free challenge cost mismatch")
		}
		result, er := battle.Run(e.Config, player.Team, target.Team, begin+r.ID+player.Battles)
		if er != nil {
			return nil, er
		}
		hash := sha256.Sum256([]byte(fmt.Sprintf("budo-melee/%d/%d/%d/%d/%s", begin, r.ID, target.ID, player.Battles, result.Report)))
		result.ReportID = "local" + hex.EncodeToString(hash[:])
		p.Replays[result.ReportID] = result
		player.Battles++
		delta := int64(0)
		award := NewAward()
		if result.Win {
			delta = 10
			if err = e.Grant(r, award, 101000, 1); err != nil {
				return nil, err
			}
		} else {
			if err = e.Grant(r, award, 100000, 100); err != nil {
				return nil, err
			}
		}
		player.Score += delta
		player.Reports = append(player.Reports, BudoReport{TargetID: target.ID, Win: result.Win, MyScore: player.Score, Score: delta, EnemyScore: target.Score, Time: e.Sec(), ReplyID: result.ReportID})
		target.Reports = append(target.Reports, BudoReport{TargetID: r.ID, Defend: true, Win: !result.Win, MyScore: target.Score, EnemyScore: player.Score, Time: e.Sec(), ReplyID: result.ReportID})
		out = map[string]any{"fightResult": result, "awardData": award, "myScore": player.Score, "addScore": delta, "targetDataList": []any{}, "myRank": 0}
	case "matchEnter", "finalEnter":
		list := []any{}
		myRank := map[string]int64{}
		for _, m := range p.Matches {
			if m.Branch != branch {
				continue
			}
			if op == "finalEnter" && m.Round < 4 {
				continue
			}
			if op == "matchEnter" && m.Round > 3 {
				continue
			}
			players := []any{}
			for _, id := range []int64{m.Left, m.Right} {
				power := int64(0)
				if v := p.Players[id]; v != nil {
					power = v.Power
				}
				players = append(players, map[string]any{"playerId": id, "power": power})
			}
			list = append(list, map[string]any{"round": m.Round*100 + m.Index + 1, "session": p.Session, "groupId": m.Index + 1, "playerList": players, "winRoleId": m.Winner, "beginTime": m.End - 3600, "overTime": m.End})
			if m.Winner == r.ID {
				myRank[fmt.Sprint(m.Round)] = 1
			}
		}
		out = map[string]any{"branchInfo": map[string]any{"areaId": 1, "branchId": branch}, "session": p.Session, "myGroup": 1, "myRank": myRank, "matchList": list, "groupList": list}
		if op == "matchEnter" {
			session := args.N("session")
			if session < 1 || session > 3 {
				session = min(int64(3), max(int64(1), (e.Sec()-begin)/86400))
			}
			group := args.N("groupId")
			if group < 1 {
				group = 1
			}
			encounters := []any{}
			groupSize := int64(1)
			for _, m := range p.Matches {
				if m.Branch != branch || m.Round != session {
					continue
				}
				groupSize = max(groupSize, m.Index/4+1)
				if m.Index/4+1 != group {
					continue
				}
				players := []any{}
				for _, id := range []int64{m.Left, m.Right} {
					power := int64(0)
					if v := p.Players[id]; v != nil {
						power = v.Power
					}
					players = append(players, map[string]any{"playerId": id, "power": power, "score": 0})
				}
				encounters = append(encounters, map[string]any{"matchPlayerMsgList": players, "fightBeginTime": m.End - 3600, "fightOverTime": m.End, "winRoleId": m.Winner, "replyId": m.Replay})
			}
			if len(encounters) == 0 {
				return nil, Deny("budo elimination group not scheduled")
			}
			out = map[string]any{"areaId": 1, "branchId": branch, "session": session, "groupId": group, "groupSize": groupSize, "round": 1, "roundSize": 1, "roundOverTime": budoRoundEnd(begin, session), "myGroup": group, "myRank": myRank, "top2": []int64{}, "encounterMsgList": encounters}
		} else {
			// Native final view indexes all seven bracket nodes even before the
			// later rounds have participants. Zero is its existing empty slot.
			finals := []any{}
			for round := int64(4); round <= 6; round++ {
				for index := int64(0); index < (int64(1) << (6 - round)); index++ {
					left, right, winner := int64(0), int64(0), int64(0)
					for _, m := range p.Matches {
						if m.Branch == branch && m.Round == round && m.Index == index {
							left, right, winner = m.Left, m.Right, m.Winner
							break
						}
					}
					finals = append(finals, map[string]any{"type": round, "round": round, "session": index + 1, "playerList": []any{map[string]any{"playerId": left}, map[string]any{"playerId": right}}, "winRoleId": winner, "beginTime": budoRoundEnd(begin, round) - 3600, "overTime": budoRoundEnd(begin, round)})
				}
			}
			out["matchList"] = finals
		}
	case "worship":
		if e.Sec() < budoRoundEnd(begin, 6) || player.Worship != 0 {
			return nil, Deny("budo worship unavailable")
		}
		a := NewAward()
		if err = e.Grant(r, a, 101000, 10); err != nil {
			return nil, err
		}
		player.Worship = 1
		out["awardData"] = a
	default:
		return nil, Deny("unsupported budo local operation")
	}
	if err = writePrivate(world, BudoLocalKey, p); err != nil {
		return nil, err
	}
	if err = writePrivate(r, BudoReportsKey, BudoReports{Account: r.Account, RoleID: r.ID, Reports: player.Reports}); err != nil {
		return nil, err
	}
	r.Set(15160, max(int64(0), 5-player.Battles))
	r.Set(12160, max(int64(0), player.Battles-5))
	r.Set(17160, 1)
	r.Set(18160, player.Branch)
	r.Set(21160, p.Session)
	if err = e.budoTaskProject(r, player, op == "battle"); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *Engine) BudoLocalReplay(world, r *storage.Role, id string) (any, error) {
	p, err := readPrivate[BudoLocalTournament](world, BudoLocalKey)
	if err != nil {
		return nil, err
	}
	player := p.Players[r.ID]
	result, ok := p.Replays[id]
	if player == nil || player.Account != r.Account || p.Server != Get(r, 1061) || !ok {
		return nil, Deny("budo replay unavailable")
	}
	return map[string]any{"fightResult": result}, nil
}
