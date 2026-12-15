package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type YanFireLoss struct {
	PlayerID    int64 `json:"playerId" msgpack:"playerId"`
	SoldierType int64 `json:"soldierType" msgpack:"soldierType"`
	Giant       int64 `json:"giant" msgpack:"giant"`
	Total       int64 `json:"totalCount" msgpack:"totalCount"`
	Before      int64 `json:"preCount" msgpack:"preCount"`
	Lost        int64 `json:"lossCount" msgpack:"lossCount"`
}
type YanFireFighter struct {
	Camp int64       `json:"camp" msgpack:"camp"`
	Loss YanFireLoss `json:"lossInfo" msgpack:"lossInfo"`
	New  bool        `json:"newTeam" msgpack:"newTeam"`
	Quit bool        `json:"quit" msgpack:"quit"`
}
type YanFireFightReport struct {
	Tile        int64             `json:"tileTid" msgpack:"tileTid"`
	Round       int64             `json:"round" msgpack:"round"`
	Attack      []*YanFireFighter `json:"attackerList" msgpack:"attackerList"`
	Defend      []*YanFireFighter `json:"defenderList" msgpack:"defenderList"`
	AttackCount int64             `json:"attackerTeamCount" msgpack:"attackerTeamCount"`
	DefendCount int64             `json:"defenderTeamCount" msgpack:"defenderTeamCount"`
	Speed       int64             `json:"leftSpeedUpTimes" msgpack:"leftSpeedUpTimes"`
	Top         []int64           `json:"top3IdList" msgpack:"top3IdList"`
	CampScores  map[int64]int64   `json:"campScoreMap" msgpack:"campScoreMap"`
}
type YanFireFightState struct {
	Camp, Next, End, Round, Speed, NPCStart int64
	Report                                  *YanFireFightReport
	Scores                                  map[int64]int64
	Camps                                   map[int64]int64
}
type YanFireCombat struct {
	Kills     map[int64]int64
	DayScores map[int64]map[int64]int64
	Sequence  int64
	Through   int64
	Fights    map[int64]*YanFireFightState
	Scores    map[int64]int64
	Wounded   map[int64]int64
	Recovered map[int64]int64
	HealLast  map[int64]int64
	Records   map[int64][]map[string]any
	Cities    []map[string]any
}

func yanFireCombat(b *YanFireBattle) *YanFireCombat {
	if b.Combat == nil {
		b.Combat = &YanFireCombat{Fights: map[int64]*YanFireFightState{}, Scores: map[int64]int64{}, Wounded: map[int64]int64{}, Recovered: map[int64]int64{}, HealLast: map[int64]int64{}, Records: map[int64][]map[string]any{}, Cities: []map[string]any{}}
	}
	return b.Combat
}
func yanFireCombatTeams(b *YanFireBattle, tile, camp int64, own bool, at ...int64) []*YanFireTeam {
	out := []*YanFireTeam{}
	for _, p := range b.Players {
		for _, team := range p.Teams {
			if (len(at) == 0 || team.ArriveMS <= at[0]*1000) && team.CurTile == tile && team.EndMS == 0 && team.Count > 0 && (team.Camp == camp) == own {
				out = append(out, team)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TeamID < out[j].TeamID })
	return out
}
func yanFireFighter(team *YanFireTeam, lost int64) *YanFireFighter {
	total := team.Count
	if team.FightTile > 0 && team.FightTotal > 0 {
		total = team.FightTotal
	}
	return &YanFireFighter{Camp: team.Camp, New: true, Loss: YanFireLoss{PlayerID: team.PlayerID, SoldierType: team.SoldierType, Giant: team.Giant, Total: total, Before: team.Count, Lost: min(team.Count, lost)}}
}

// Advance every city and recovery on one persisted event clock.
func (e *Engine) yanFireCombatTick(b *YanFireBattle) {
	c := yanFireCombat(b)
	now := min(e.Sec(), b.Period+106*3600)
	if c.Through == 0 {
		c.Through = b.Period + 34*3600
	}
	if now < c.Through {
		return
	}
	e.yanFireCombatTickAt(b, c.Through)
	for c.Through < now {
		next := yanFireJungleNext(b, c.Through, now)
		for _, p := range b.Players {
			for _, team := range p.Teams {
				arrival := (team.ArriveMS + 999) / 1000
				if team.EndMS == 0 && arrival > c.Through && arrival < next {
					next = arrival
				}
			}
		}
		for _, f := range c.Fights {
			if f.End == 0 && f.Next > c.Through && f.Next < next {
				next = f.Next
			}
		}
		e.yanFireCombatTickAt(b, next)
		c.Through = next
	}
}
func (e *Engine) yanFireCombatTickAt(b *YanFireBattle, now int64) {
	e.yanFireEconomyTick(b, now)
	c := yanFireCombat(b)
	for _, p := range b.Players {
		last := c.HealLast[p.ID]
		if last > 0 && now > last {
			n := min(c.Wounded[p.ID], now-last)
			c.Wounded[p.ID] -= n
			c.Recovered[p.ID] += n
			c.HealLast[p.ID] = now
		}
	}
	e.yanFireJungleTickAt(b, now)
	ids := []int64{}
	for id := range b.Tiles {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		tile := b.Tiles[id]
		// Jungle battlefields have their own scheduled multi-front contract.
		// They are handled by the jungle group, not ordinary city occupation.
		if kind := e.Config.Get("YanFireCity", id).N("type"); kind == 7 || kind == 9 {
			continue
		}
		enemies := yanFireCombatTeams(b, id, tile.Camp, false, now)
		f := c.Fights[id]
		if (f == nil || f.End > 0) && len(enemies) > 0 && now < b.Period+106*3600 {
			start := max(b.Period+34*3600, enemies[0].ArriveMS/1000)
			if f != nil {
				start = max(start, f.End)
			}
			f = &YanFireFightState{Camp: enemies[0].Camp, Next: start + 60, NPCStart: tile.NPCCount * tile.NPCPower, Scores: map[int64]int64{}, Camps: map[int64]int64{}}
			c.Fights[id] = f
		}
		if f == nil || f.End > 0 {
			tile.InFight = false
			continue
		}
		if f.Scores == nil {
			f.Scores = map[int64]int64{}
		}
		if f.Camps == nil {
			f.Camps = map[int64]int64{}
		}
		attack := yanFireCombatTeams(b, id, f.Camp, true, now)
		defend := yanFireCombatTeams(b, id, tile.Camp, true, now)
		for _, team := range append(append([]*YanFireTeam{}, attack...), defend...) {
			if team.FightTile == 0 {
				team.FightTotal = team.Count
			}
			team.FightTile = id
		}
		tile.InFight = len(attack) > 0
		if len(attack) == 0 {
			f.End = now
			tile.InFight = false
			for _, team := range defend {
				team.FightTile = 0
			}
			continue
		}
		if f.Report == nil {
			f.Report = &YanFireFightReport{Tile: id, Attack: []*YanFireFighter{}, Defend: []*YanFireFighter{}, Top: []int64{}, CampScores: map[int64]int64{}}
			for _, team := range attack[:min(5, len(attack))] {
				f.Report.Attack = append(f.Report.Attack, yanFireFighter(team, 0))
			}
			for _, team := range defend[:min(5, len(defend))] {
				f.Report.Defend = append(f.Report.Defend, yanFireFighter(team, 0))
			}
			if tile.NPCCount > 0 {
				f.Report.Defend = append(f.Report.Defend, &YanFireFighter{Camp: tile.Camp, New: true, Loss: YanFireLoss{PlayerID: -id, SoldierType: 1, Total: f.NPCStart, Before: tile.NPCCount * tile.NPCPower}})
			}
			f.Report.AttackCount = int64(len(attack))
			f.Report.DefendCount = int64(len(defend))
			if tile.NPCCount > 0 {
				f.Report.DefendCount += tile.NPCCount
			}
		}
		for steps := 0; now >= f.Next && f.End == 0 && steps < 200; steps++ {
			attack = yanFireCombatTeams(b, id, f.Camp, true, now)
			defend = yanFireCombatTeams(b, id, tile.Camp, true, now)
			if len(attack) == 0 {
				f.End = f.Next
				break
			}
			activeA := attack[:min(5, len(attack))]
			activeD := defend[:min(4, len(defend))]
			powerA, powerD := float64(0), float64(tile.NPCCount*tile.NPCPower)
			for _, team := range activeA {
				powerA += float64(team.Count) * math.Sqrt(float64(max(1, team.Power)))
			}
			for _, team := range activeD {
				powerD += float64(team.Count) * math.Sqrt(float64(max(1, team.Power)))
			}
			report := &YanFireFightReport{Tile: id, Round: f.Round + 1, Attack: []*YanFireFighter{}, Defend: []*YanFireFighter{}, AttackCount: int64(len(attack)), DefendCount: int64(len(defend)), Speed: f.Speed, Top: []int64{}, CampScores: map[int64]int64{}}
			for _, team := range activeA {
				loss := int64(math.Ceil(powerD / float64(max(1, len(activeA))) / math.Sqrt(float64(max(1, team.Power))) / 10))
				report.Attack = append(report.Attack, yanFireFighter(team, loss))
			}
			for _, team := range activeD {
				loss := int64(math.Ceil(powerA / float64(len(activeD)+1) / math.Sqrt(float64(max(1, team.Power))) / 10))
				report.Defend = append(report.Defend, yanFireFighter(team, loss))
			}
			if tile.NPCCount > 0 {
				loss := min(tile.NPCCount, max(1, int64(math.Ceil(powerA/float64(len(activeD)+1)/float64(max(1, tile.NPCPower))/10))))
				report.Defend = append(report.Defend, &YanFireFighter{Camp: tile.Camp, New: true, Loss: YanFireLoss{PlayerID: -id, SoldierType: 1, Total: f.NPCStart, Before: tile.NPCCount * tile.NPCPower, Lost: loss * tile.NPCPower}})
				report.DefendCount += tile.NPCCount
				tile.NPCCount -= loss
			}
			fighters := append(append([]*YanFireFighter{}, report.Attack...), report.Defend...)
			for _, side := range fighters {
				if side.Loss.PlayerID <= 0 {
					continue
				}
				for _, p := range b.Players {
					if p.ID != side.Loss.PlayerID {
						continue
					}
					team := p.Teams[side.Loss.SoldierType]
					team.Count -= side.Loss.Lost
					c.Wounded[p.ID] += side.Loss.Lost / 2
					c.HealLast[p.ID] = f.Next
					if team.Count == 0 {
						team.FightTile = 0
						team.CurTile = e.Config.Get("YanFireCamp", team.Camp).N("born_city")
						team.FinalTile = team.CurTile
					}
				}
			}
			recordSide := func(sides, enemies []*YanFireFighter) {
				for sideIndex, side := range sides {
					if side.Loss.PlayerID > 0 && len(enemies) > 0 {
						score := int64(0)
						for _, enemy := range enemies {
							score += enemy.Loss.Lost
						}
						kills := int64(0)
						for _, enemy := range enemies {
							n := enemy.Loss.Lost
							if enemy.Loss.PlayerID < 0 {
								n /= max(int64(1), tile.NPCPower)
							}
							kills += n
						}
						quota := kills / int64(len(sides))
						if int64(sideIndex) < kills%int64(len(sides)) {
							quota++
						}
						yanFireRecordKills(b, side.Loss.PlayerID, quota)
						score /= int64(len(sides))
						c.Scores[side.Loss.PlayerID] += score
						yanFireRecordDayScore(b, side.Loss.PlayerID, f.Next, score)
						f.Scores[side.Loss.PlayerID] += score
						f.Camps[side.Loss.PlayerID] = side.Camp
						report.CampScores[side.Camp] += score
						c.Records[side.Loss.PlayerID] = append(c.Records[side.Loss.PlayerID], map[string]any{"tileTid": id, "time": f.Next * 1000, "myLossInfo": side.Loss, "enemyLossInfo": enemies[0].Loss, "score": score})
						if len(c.Records[side.Loss.PlayerID]) > 50 {
							c.Records[side.Loss.PlayerID] = c.Records[side.Loss.PlayerID][len(c.Records[side.Loss.PlayerID])-50:]
						}
					}
				}
			}
			recordSide(report.Attack, report.Defend)
			recordSide(report.Defend, report.Attack)
			top := map[int64]bool{}
			for _, side := range fighters {
				if side.Loss.PlayerID > 0 && c.Scores[side.Loss.PlayerID] > 0 {
					top[side.Loss.PlayerID] = true
				}
			}
			for id := range top {
				report.Top = append(report.Top, id)
			}
			sort.Slice(report.Top, func(i, j int) bool {
				if c.Scores[report.Top[i]] != c.Scores[report.Top[j]] {
					return c.Scores[report.Top[i]] > c.Scores[report.Top[j]]
				}
				return report.Top[i] < report.Top[j]
			})
			if len(report.Top) > 3 {
				report.Top = report.Top[:3]
			}
			f.Report = report
			f.Round = report.Round
			liveA := yanFireCombatTeams(b, id, f.Camp, true, now)
			liveD := yanFireCombatTeams(b, id, tile.Camp, true, now)
			if len(liveA) == 0 || len(liveD) == 0 && tile.NPCCount == 0 {
				old := tile.Camp
				if len(liveA) > 0 {
					tile.Camp = f.Camp
					if tile.Camp != old {
						tile.Master = 0
					}
				}
				f.End = f.Next
				tile.InFight = false
				for _, team := range append(liveA, liveD...) {
					team.FightTile = 0
				}
				rank := func(camp int64) []any {
					ids := []int64{}
					for id := range f.Scores {
						if f.Camps[id] == camp {
							ids = append(ids, id)
						}
					}
					sort.Slice(ids, func(i, j int) bool {
						if f.Scores[ids[i]] != f.Scores[ids[j]] {
							return f.Scores[ids[i]] > f.Scores[ids[j]]
						}
						return ids[i] < ids[j]
					})
					out := []any{}
					for _, id := range ids[:min(3, len(ids))] {
						out = append(out, map[string]any{"key": id, "value": f.Scores[id]})
					}
					return out
				}
				c.Sequence++
				c.Cities = append(c.Cities, map[string]any{"seq": c.Sequence, "city": id, "time": f.Next * 1000, "type": 1, "result": len(liveA) > 0, "oldCamp": old, "newCamp": tile.Camp, "attackCamp": f.Camp, "attackerList": rank(f.Camp), "defenderList": rank(old)})
				if len(c.Cities) > 50 {
					c.Cities = c.Cities[len(c.Cities)-50:]
				}
			}
			seconds := int64(60)
			if f.Speed > 0 {
				f.Speed--
			}
			if f.Speed > 0 {
				seconds = 10
			}
			f.Next += seconds
		}
		if now >= b.Period+106*3600 {
			f.End = now
			tile.InFight = false
			for _, team := range append(attack, defend...) {
				team.FightTile = 0
			}
		}
	}
	// A late poll may settle historical rounds. Finish their elapsed healing in
	// this same transaction so a second poll at the same time cannot add recovery.
	for _, p := range b.Players {
		last := c.HealLast[p.ID]
		if last > 0 && now > last {
			n := min(c.Wounded[p.ID], now-last)
			c.Wounded[p.ID] -= n
			c.Recovered[p.ID] += n
			c.HealLast[p.ID] = now
		}
	}
}
func (e *Engine) yanFireCombatProject(actor *storage.Role, b *YanFireBattle) {
	c := yanFireCombat(b)
	actor.Set(25195, c.Scores[actor.ID])
	actor.Set(14195, c.Wounded[actor.ID])
	actor.Set(15195, c.Recovered[actor.ID])
	actor.Set(31195, c.HealLast[actor.ID])
}

func (e *Engine) YanFireCombatCommand(shared, actor *storage.Role, op string, id, tile, use int64) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return nil, err
	}
	b, err := e.yanFireBattle(shared, func() int64 { s, _, _ := e.activityPeriod(); return s }())
	if err != nil {
		return nil, err
	}
	c := yanFireCombat(b)
	p := b.Players[actor.Account]
	var out any
	switch op {
	case "getSelfReport":
		list := c.Records[actor.ID]
		if list == nil {
			list = []map[string]any{}
		}
		out = map[string]any{"reportList": list}
	case "getCityReport":
		list := []map[string]any{}
		for _, record := range c.Cities {
			old, attack, next := gameconfig.Number(record["oldCamp"]), gameconfig.Number(record["attackCamp"]), gameconfig.Number(record["newCamp"])
			if p.Camp != old && p.Camp != attack {
				continue
			}
			v := map[string]any{}
			for k, x := range record {
				v[k] = x
			}
			v["type"] = int64(1)
			v["enemyCampId"] = old
			if p.Camp == old {
				v["type"] = int64(2)
				v["enemyCampId"] = attack
			}
			v["result"] = p.Camp == next
			list = append(list, v)
		}
		out = map[string]any{"cityReportList": list}
	case "getTileDetail":
		city := b.Tiles[tile]
		if city == nil {
			return nil, Deny("unknown city")
		}
		defend, attack, npc := []any{}, []any{}, []any{}
		for _, team := range yanFireCombatTeams(b, tile, city.Camp, true) {
			defend = append(defend, yanFireFighter(team, 0))
		}
		for _, team := range yanFireCombatTeams(b, tile, city.Camp, false) {
			attack = append(attack, yanFireFighter(team, 0))
		}
		for i := int64(0); i < city.NPCCount; i++ {
			npc = append(npc, map[string]any{"id": i + 1, "maxHp": city.NPCPower})
		}
		speed := int64(0)
		if f := c.Fights[tile]; f != nil {
			speed = f.Speed
		}
		out = map[string]any{"tileTid": tile, "defenderList": defend, "attackerList": attack, "npcList": npc, "masterId": city.Master, "leftSpeedUpTimes": speed}
	case "fight":
		f := c.Fights[tile]
		if f == nil || f.Report == nil {
			return nil, Deny("no battle at this tile")
		}
		out = f.Report
	case "fightSpeedUp":
		f := c.Fights[tile]
		if f == nil || f.End > 0 || use <= 0 || use > 100 || f.Speed+use > 100 {
			return nil, Deny("battle acceleration unavailable")
		}
		present := false
		for _, team := range p.Teams {
			if team.FightTile == tile {
				present = true
			}
		}
		if !present {
			return nil, Deny("not participating in this battle")
		}
		if err = Spend(actor, 161001, use); err != nil {
			return nil, err
		}
		if f.Speed == 0 {
			f.Next = max(e.Sec(), f.Next-50)
		}
		f.Speed += use
		out = map[string]any{"leftSpeedUpTimes": f.Speed}
	case "woundedSummon":
		if e.Sec() >= b.Period+106*3600 {
			return nil, Deny("wounded recruitment closed")
		}
		n := min(c.Recovered[actor.ID], p.ReserveCap-p.Reserve)
		if n <= 0 {
			return nil, Deny("no recovered soldiers or reserve capacity")
		}
		c.Recovered[actor.ID] -= n
		p.Reserve += n
		out = map[string]any{"count": n, "reserve": p.Reserve}
	default:
		return nil, Deny("unknown yan fire combat command")
	}
	e.yanFireBattleProject(actor, p)
	e.yanFireCombatProject(actor, b)
	if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	return out, nil
}
