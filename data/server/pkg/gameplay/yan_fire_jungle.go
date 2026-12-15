package gameplay

import (
	"math"
	"shiguang/pkg/storage"
	"sort"
)

type YanFireJungleRound struct {
	Index, Start, End, EndMS, Winner int64
	Scores                           map[int64]int64
	Camps                            map[int64]int64
	Next                             map[int64]int64
	NPC                              map[int64]int64
}
type YanFireJungle struct{ Rounds map[int64]*YanFireJungleRound }

func yanFireJungle(b *YanFireBattle) *YanFireJungle {
	if b.Jungle == nil {
		b.Jungle = &YanFireJungle{Rounds: map[int64]*YanFireJungleRound{}}
	}
	return b.Jungle
}
func yanFireJungleWindow(period, at int64) (index, start, end int64) {
	for i, pair := range [][2]int64{{34, 36}, {36, 48}, {48, 60}, {60, 72}, {72, 96}} {
		a, z := period+pair[0]*3600, period+pair[1]*3600
		if at >= a && at < z {
			return int64(i + 1), a, z
		}
	}
	return 0, 0, 0
}
func yanFireJungleCamp(index int64) int64 {
	if index == 5 {
		return 7
	}
	if index%2 == 0 {
		return 6
	}
	return 5
}
func yanFireJungleNext(b *YanFireBattle, after, until int64) int64 {
	for _, h := range []int64{34, 36, 48, 60, 72, 96} {
		v := b.Period + h*3600
		if v > after && v < until {
			until = v
		}
	}
	for _, r := range yanFireJungle(b).Rounds {
		if r.EndMS == 0 {
			for _, v := range r.Next {
				if v > after && v < until {
					until = v
				}
			}
		}
	}
	return until
}
func yanFireJungleScores(r *YanFireJungleRound) map[int64]int64 {
	m := map[int64]int64{}
	for id, n := range r.Scores {
		m[r.Camps[id]] += n
	}
	return m
}
func (e *Engine) yanFireJungleRetreat(b *YanFireBattle, at int64) {
	for _, p := range b.Players {
		for _, team := range p.Teams {
			if team.EndMS == 0 && team.ArriveMS <= at*1000 && e.Config.Get("YanFireCity", team.CurTile).N("type") == 9 {
				team.CurTile = e.Config.Get("YanFireCamp", p.Camp).N("born_city")
				team.FinalTile = team.CurTile
				team.FightTile = 0
				team.Path = []int64{}
				team.EndMS = 0
			}
		}
	}
}
func (e *Engine) yanFireJungleEnd(b *YanFireBattle, r *YanFireJungleRound, at int64) {
	r.EndMS = at * 1000
	scores := yanFireJungleScores(r)
	for camp := int64(1); camp <= 3; camp++ {
		if scores[camp] > 0 && (r.Winner == 0 || scores[camp] > scores[r.Winner]) {
			r.Winner = camp
		}
	}
	e.yanFireJungleRetreat(b, at)
	for id := range r.Next {
		if f := yanFireCombat(b).Fights[id]; f != nil {
			f.End = at
		}
		b.Tiles[id].InFight = false
	}
}

// Runs on the same chronological event clock as ordinary battles and healing.
func (e *Engine) yanFireJungleTickAt(b *YanFireBattle, at int64) {
	j := yanFireJungle(b)
	c := yanFireCombat(b)
	for _, r := range j.Rounds {
		if r.EndMS == 0 && at >= r.End {
			e.yanFireJungleEnd(b, r, r.End)
		}
	}
	index, start, end := yanFireJungleWindow(b.Period, at)
	if index == 0 {
		e.yanFireJungleRetreat(b, at)
		return
	}
	r := j.Rounds[index]
	if r == nil {
		r = &YanFireJungleRound{Index: index, Start: start, End: end, Scores: map[int64]int64{}, Camps: map[int64]int64{}, Next: map[int64]int64{}, NPC: map[int64]int64{}}
		j.Rounds[index] = r
	}
	if r.EndMS > 0 {
		e.yanFireJungleRetreat(b, at)
		return
	}
	ids := []int64{}
	for id := range b.Tiles {
		if e.Config.Get("YanFireCity", id).N("type") == 9 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		tile := b.Tiles[id]
		row := e.Config.Get("YanFireCity", id)
		tile.Camp = yanFireJungleCamp(index)
		teams := yanFireCombatTeams(b, id, tile.Camp, false, at)
		if len(teams) == 0 {
			tile.InFight = false
			continue
		}
		if r.Next[id] == 0 {
			r.Next[id] = max(start, (teams[0].ArriveMS+999)/1000) + 60
			r.NPC[id] = row.N("army_count")
			c.Fights[id] = &YanFireFightState{Camp: teams[0].Camp, Next: r.Next[id], NPCStart: row.N("army_count") * row.N("army_power"), Scores: map[int64]int64{}, Camps: map[int64]int64{}}
		}
		tile.NPCCount = r.NPC[id]
		f := c.Fights[id]
		tile.InFight = true
		report := &YanFireFightReport{Tile: id, Round: f.Round, Attack: []*YanFireFighter{}, Defend: []*YanFireFighter{}, Top: []int64{}, CampScores: map[int64]int64{}}
		for _, team := range teams {
			if team.FightTile == 0 {
				team.FightTotal = team.Count
			}
			team.FightTile = id
			report.Attack = append(report.Attack, yanFireFighter(team, 0))
		}
		report.AttackCount = int64(len(teams))
		report.DefendCount = tile.NPCCount
		report.Defend = append(report.Defend, &YanFireFighter{Camp: tile.Camp, New: true, Loss: YanFireLoss{PlayerID: -id, SoldierType: 1, Total: f.NPCStart, Before: tile.NPCCount * tile.NPCPower}})
		if at < r.Next[id] {
			if f.Report == nil {
				f.Report = report
			}
			continue
		}
		power := float64(0)
		for _, team := range teams {
			power += float64(team.Count) * math.Sqrt(float64(max(1, team.Power)))
		}
		lossNPC := min(tile.NPCCount, max(int64(1), int64(math.Ceil(power/float64(max(1, tile.NPCPower))/10))))
		report.Round++
		report.Defend[0].Loss.Lost = lossNPC * tile.NPCPower
		for i, team := range teams {
			lost := min(team.Count, int64(math.Ceil(float64(tile.NPCCount*tile.NPCPower)/float64(len(teams))/math.Sqrt(float64(max(1, team.Power)))/10)))
			report.Attack[i].Loss.Lost = lost
			team.Count -= lost
			c.Wounded[team.PlayerID] += lost / 2
			c.HealLast[team.PlayerID] = at
			quota := lossNPC / int64(len(teams))
			if int64(i) < lossNPC%int64(len(teams)) {
				quota++
			}
			yanFireRecordKills(b, team.PlayerID, quota)
			score := lossNPC * tile.NPCPower / int64(len(teams))
			r.Scores[team.PlayerID] += score
			r.Camps[team.PlayerID] = team.Camp
			c.Scores[team.PlayerID] += score
			yanFireRecordDayScore(b, team.PlayerID, at, score)
			f.Scores[team.PlayerID] += score
			f.Camps[team.PlayerID] = team.Camp
			report.CampScores[team.Camp] += score
			c.Records[team.PlayerID] = append(c.Records[team.PlayerID], map[string]any{"tileTid": id, "time": at * 1000, "myLossInfo": report.Attack[i].Loss, "enemyLossInfo": report.Defend[0].Loss, "score": score})
			if len(c.Records[team.PlayerID]) > 50 {
				c.Records[team.PlayerID] = c.Records[team.PlayerID][len(c.Records[team.PlayerID])-50:]
			}
			if team.Count == 0 {
				team.FightTile = 0
				team.CurTile = e.Config.Get("YanFireCamp", team.Camp).N("born_city")
				team.FinalTile = team.CurTile
			}
		}
		r.NPC[id] -= lossNPC
		tile.NPCCount = r.NPC[id]
		f.Round = report.Round
		f.Report = report
		r.Next[id] = at + 60
		f.Next = r.Next[id]
	}
	// Resolve a simultaneous round across all fronts before comparing camps.
	for _, score := range yanFireJungleScores(r) {
		if score >= 100 {
			e.yanFireJungleEnd(b, r, at)
			break
		}
	}
}

type YanFireJungleReceipt struct{ Period, Settled int64 }

func yanFireJungleProject(actor *storage.Role, b *YanFireBattle) error {
	latest := int64(0)
	for index, r := range yanFireJungle(b).Rounds {
		if r.EndMS > 0 && r.Winner > 0 {
			latest = max(latest, index)
		}
	}
	actor.Set(60195, latest)
	receipt, err := readPrivate[YanFireJungleReceipt](actor, "yanFire:jungle-receipt:v1")
	if err != nil {
		return err
	}
	if receipt.Period != b.Period {
		receipt = YanFireJungleReceipt{Period: b.Period}
	}
	actor.Set(46195, receipt.Settled)
	return writePrivate(actor, "yanFire:jungle-receipt:v1", receipt)
}
func (e *Engine) YanFireJungleCommand(shared, actor *storage.Role, op string, id, index int64) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return nil, err
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return nil, err
	}
	j := yanFireJungle(b)
	p := b.Players[actor.Account]
	latest := int64(0)
	for n := range j.Rounds {
		latest = max(latest, n)
	}
	if op == "getJungleRecord" {
		records := []any{}
		for n := int64(1); n <= 5; n++ {
			r := j.Rounds[n]
			if r == nil || r.EndMS == 0 || r.Winner == 0 {
				continue
			}
			scores := yanFireJungleScores(r)
			list := []any{}
			for camp := int64(1); camp <= 3; camp++ {
				list = append(list, map[string]any{"key": camp, "value": scores[camp]})
			}
			records = append(records, map[string]any{"index": n, "endMs": r.EndMS, "winCamp": r.Winner, "campScoreList": list})
		}
		return map[string]any{"jungleRecordList": records}, nil
	}
	if op == "getJungleRank" {
		list := []any{}
		r := j.Rounds[latest]
		for camp := int64(1); camp <= 3; camp++ {
			score := int64(0)
			members := map[int64]int64{}
			if r != nil {
				for role, n := range r.Scores {
					if r.Camps[role] == camp {
						members[role] = n
						score += n
					}
				}
			}
			list = append(list, map[string]any{"campId": camp, "campScore": score, "playerIdScoreMap": members})
		}
		return map[string]any{"campScoreList": list}, nil
	}
	if op != "settleJungleReward" || index < 1 || index > 5 {
		return nil, Deny("unknown jungle operation")
	}
	receipt, err := readPrivate[YanFireJungleReceipt](actor, "yanFire:jungle-receipt:v1")
	if err != nil {
		return nil, err
	}
	r := j.Rounds[index]
	if receipt.Period != b.Period || index <= receipt.Settled || r == nil || r.EndMS == 0 || r.Winner == 0 {
		return nil, Deny("jungle result unavailable or settled")
	}
	award := NewAward()
	for n := receipt.Settled + 1; n <= index; n++ {
		round := j.Rounds[n]
		if round != nil && round.EndMS > 0 && round.Winner == p.Camp {
			if err = e.Grant(actor, award, 101000, specialFixedReward("YanJungle")); err != nil {
				return nil, err
			}
		}
	}
	receipt.Settled = index
	actor.Set(46195, index)
	if err = writePrivate(actor, "yanFire:jungle-receipt:v1", receipt); err != nil {
		return nil, err
	}
	scores := yanFireJungleScores(r)
	rank := int64(0)
	if scores[p.Camp] > 0 {
		rank = 1
		for camp, score := range scores {
			if score > scores[p.Camp] || score == scores[p.Camp] && camp < p.Camp {
				rank++
			}
		}
	}
	return map[string]any{"rank": rank, "score": scores[p.Camp], "topCampId": r.Winner, "awardData": award}, nil
}
