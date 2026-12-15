package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

// Explicit local rules: fourteen-day seasons, configured NPCs, no cross-server writes.
const worldTicket int64 = 110113

type worldPeriod struct {
	ID    int64 `json:"id" msgpack:"id"`
	Start int64 `json:"startTime" msgpack:"startTime"`
	End   int64 `json:"endTime" msgpack:"endTime"`
	Army  int64 `json:"armyType" msgpack:"armyType"`
}

func (e *Engine) WorldSchedule() []worldPeriod {
	day := (e.Sec() + 28800) / 86400
	start := (day/14)*14*86400 - 28800
	durations := []int64{1, 1, 3, 2, 1, 2, 2, 1, 1}
	armies := []int64{0, 0, 1, 2, 0, 3, 4, 0, 0}
	list := []worldPeriod{}
	for i, d := range durations {
		list = append(list, worldPeriod{int64(i + 1), start * 1000, (start + d*86400) * 1000, armies[i]})
		start += d * 86400
	}
	return list
}
func (e *Engine) worldPeriod() worldPeriod {
	for _, p := range e.WorldSchedule() {
		if p.Start <= e.Sec()*1000 && p.End > e.Sec()*1000 {
			return p
		}
	}
	return worldPeriod{}
}
func (e *Engine) resetTaskLibrary(r *storage.Role, lib int64, reset bool) {
	r.Set(Key(28010, lib), 1)
	for _, t := range e.Config.Tables["ComTask"] {
		if t.N("lib") != lib || (!reset && Get(r, Key(27010, t.N("tid"))) != 0) {
			continue
		}
		r.Set(Key(27010, t.N("tid")), 1)
		value, err := e.Value(r, t["need_con"])
		if err == nil {
			r.Set(Key(26010, t.N("tid")), value)
		}
	}
}
func (e *Engine) WorldDaily(r *storage.Role) error {
	if Get(r, Key(2004, 6010)) == 0 {
		return nil
	}
	day := (e.Sec() + 28800) / 86400
	if err := e.worldSettle(r, day); err != nil {
		return err
	}
	if last, ok := state(r)["world:day"]; !ok || last < day {
		state(r)["world:day"] = day
		for _, key := range []int64{3193, 4193, 7193} {
			r.Set(key, 0)
		}
		// Free daily tickets do not accumulate on days when the role never logs in.
		if n := Get(r, Key(13005, worldTicket)); n < 5 {
			if err := e.Grant(r, NewAward(), worldTicket, 5-n); err != nil {
				return err
			}
		}
		e.resetTaskLibrary(r, 201, true)
	}
	r.Set(8193, 1)
	r.Set(12193, e.worldPeriod().Army > 0)
	for _, typ := range e.Config.Tables["SoldierType"] {
		id := typ.N("tid")
		key := strconv.FormatInt(Key(4199, id), 10)
		if _, exists := r.Attributes[key]; !exists {
			ids := []string{}
			for _, g := range e.Config.Tables["Giant"] {
				if g.N("soldier_type") == id && Get(r, Key(1022, g.N("tid"))) > 0 && len(ids) < 5 {
					ids = append(ids, fmt.Sprint(g.N("tid")))
				}
			}
			r.Set(Key(4199, id), strings.Join(ids, ";"))
		}
		var power int64
		for _, g := range worldGiantIDs(r, id) {
			power += Get(r, Key(52099, g))
		}
		r.Set(Key(5199, id), power)
	}
	return nil
}

func worldGiantIDs(r *storage.Role, army int64) []int64 {
	v, _ := r.Attributes[strconv.FormatInt(Key(4199, army), 10)].(string)
	ids := []int64{}
	for _, part := range strings.Split(v, ";") {
		id, err := strconv.ParseInt(part, 10, 64)
		if err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
func (e *Engine) WorldEmbattle(r *storage.Role, army int64, ids []int64) error {
	if Get(r, Key(2004, 6010)) == 0 || e.Config.Get("SoldierType", army) == nil || len(ids) > 5 {
		return Deny("invalid world formation")
	}
	seen := map[int64]bool{}
	parts := []string{}
	for i, id := range ids {
		if id != 0 {
			g := e.Config.Get("Giant", id)
			if g == nil || g.N("soldier_type") != army || Get(r, Key(1022, id)) == 0 || seen[id] {
				return Deny("invalid formation giant")
			}
			if err := e.Require(r, e.Config.Get("GiantTeam", int64(i+1))["need_con"], 0); err != nil {
				return err
			}
			seen[id] = true
		}
		parts = append(parts, fmt.Sprint(id))
	}
	r.Set(Key(4199, army), strings.Join(parts, ";"))
	return nil
}

func (e *Engine) worldTeams(r *storage.Role, npc gameconfig.Row) (battle.Team, battle.Team, error) {
	own := battle.Team{Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
	enemy := battle.Team{}
	for i, id := range worldGiantIDs(r, npc.N("army_type")) {
		if id == 0 {
			continue
		}
		if Get(r, Key(1022, id)) == 0 || e.Config.Get("Giant", id).N("soldier_type") != npc.N("army_type") {
			return own, enemy, Deny("invalid saved formation")
		}
		g, err := e.combatGiant(r, id, int64(i+1))
		if err != nil {
			return own, enemy, err
		}
		own.Giants = append(own.Giants, g)
		own.HP += g.HP
		own.Attack += g.Attack
	}
	if len(own.Giants) == 0 {
		return own, enemy, Deny("deploy world conflict formation first")
	}
	for i, raw := range npc.A("giant_list") {
		g, err := e.combatGiant(&storage.Role{Attributes: map[string]any{}}, gameconfig.Number(raw), int64(i+1))
		if err != nil {
			return own, enemy, err
		}
		g.Attack = max(1, npc.N("power")/int64(len(npc.A("giant_list")))/11)
		g.HP = g.Attack * 10
		g.MaxHP = g.HP
		enemy.Giants = append(enemy.Giants, g)
		enemy.HP += g.HP
		enemy.Attack += g.Attack
	}
	err := e.companionTeam(r, &own)
	return own, enemy, err
}
func (e *Engine) WorldMatches(r *storage.Role) []any {
	p := e.worldPeriod()
	out := []any{}
	for _, npc := range e.Config.Tables["WorldConflictNpc"] {
		if npc.N("army_type") != p.Army {
			continue
		}
		giant := gameconfig.Number(npc.A("giant_list")[0])
		out = append(out, map[string]any{"playerId": npc.N("tid"), "power": npc.N("power"), "score": 10, "title": 0, "giantData": map[string]any{"giantTid": giant, "giant": giant, "level": 1, "skinTid": e.Config.Get("Giant", giant).N("default_skin")}})
	}
	return out
}

type worldRecord struct {
	Target int64         `json:"targetId" msgpack:"targetId"`
	Player int64         `json:"playerId" msgpack:"playerId"`
	Time   int64         `json:"battleTime" msgpack:"battleTime"`
	Win    bool          `json:"win" msgpack:"win"`
	Result battle.Result `json:"result" msgpack:"result"`
}

func (e *Engine) World(r *storage.Role, op string, target int64) (any, error) {
	if Get(r, Key(2004, 6010)) == 0 {
		return nil, Deny("world conflict locked")
	}
	if err := e.WorldDaily(r); err != nil {
		return nil, err
	}
	switch op {
	case "getSchedule":
		return map[string]any{"periodList": e.WorldSchedule()}, nil
	case "getUserPvpData":
		rank := int64(0)
		if state(r)["world:score"] > 0 {
			rank = 1
		}
		return map[string]any{"info": map[string]any{"score": state(r)["world:score"], "scoreRank": rank, "powerRank": 1, "totalRank": rank, "title": 0, "bigGroup": worldGroup(r), "lastBigGroup": max(1, state(r)["world:last-group"]), "settleBigGroup": worldGroup(r), "lastMinGroupRank": state(r)["world:last-rank"], "lastCard": 0, "upRank": 1, "downRank": 0, "round": (e.Sec()+28800)/86400/14 + 1}}, nil
	case "getChallengeList":
		return map[string]any{"challengeList": e.WorldMatches(r)}, nil
	case "refresh":
		// There is one configured robot per army. Refresh is free in the local mode.
		r.Set(6193, e.Sec()*1000)
		r.Set(7193, Get(r, 7193)+1)
		return map[string]any{"challengeList": e.WorldMatches(r)}, nil
	case "fightReport":
		records, err := readPrivate[[]worldRecord](r, "world:records")
		if records == nil {
			records = []worldRecord{}
		}
		return map[string]any{"reportList": records}, err
	case "worship":
		week := ((e.Sec()+28800)/86400 + 3) / 7
		if old, ok := state(r)["world:worship"]; ok && old == week {
			return nil, Deny("already worshipped this week")
		}
		a := NewAward()
		if err := e.Grant(r, a, 101000, 20); err != nil {
			return nil, err
		}
		state(r)["world:worship"] = week
		r.Set(1193, e.Sec()*1000)
		return map[string]any{"award": a}, nil
	case "battle":
		p := e.worldPeriod()
		npc := e.Config.Get("WorldConflictNpc", target)
		if p.Army == 0 || npc == nil || npc.N("army_type") != p.Army {
			return nil, Deny("opponent unavailable in this period")
		}
		if err := Spend(r, worldTicket, 1); err != nil {
			return nil, err
		}
		own, enemy, err := e.worldTeams(r, npc)
		if err != nil {
			return nil, err
		}
		state(r)["world:attempt"]++
		res, err := battle.Run(e.Config, own, enemy, r.ID^target^state(r)["world:attempt"])
		if err != nil {
			return nil, err
		}
		for _, period := range []string{"daily", "weekly", "season"} {
			state(r)["world:participated:"+period] = 1
		}
		r.Set(2193, e.Sec()*1000)
		r.Set(3193, Get(r, 3193)+1)
		r.Set(13193, Get(r, 13193)+1)
		if res.Win {
			r.Set(4193, Get(r, 4193)+1)
			r.Set(14193, Get(r, 14193)+1)
			state(r)["world:score"] += 10
			state(r)[fmt.Sprintf("world:army-score:%d", p.Army)] += 10
		}
		records, err := readPrivate[[]worldRecord](r, "world:records")
		if err != nil {
			return nil, err
		}
		records = append(records, worldRecord{target, r.ID, e.Sec() * 1000, res.Win, res})
		if len(records) > 30 {
			records = records[len(records)-30:]
		}
		if err := writePrivate(r, "world:records", records); err != nil {
			return nil, err
		}
		return map[string]any{"win": res.Win, "result": res, "score": state(r)["world:score"], "rank": 1, "title": 0, "challengeList": e.WorldMatches(r)}, nil
	}
	return nil, Deny("unknown world conflict operation")
}
func (e *Engine) LocalBackendConfigs() []any {
	values := map[string]string{"CL_WORLD_CONFLICT_COST_ITEM_ID": fmt.Sprint(worldTicket), "CL_WORLD_CONFLICT_REFRESH_COST": "0", "CL_WORLD_CONFLICT_REFRESH_FREE_NUM": "100000", "CL_WORLD_CONFLICT_REFRESH_PAY_NUM": "0", "CL_WORLD_CONFLICT_REPORT_MAX_NUM": "30", "CL_WORLD_CONFLICT_SUPREMACY_RANK_NUM": "1", "CL_WORLD_CONFLICT_ACTIVE_DAYS": "14", "CL_WORLD_CONFLICT_BATTLE_NUM_DAILY": "5", "CL_WORLD_CONFLICT_PROMOTE_CONFIG": "1=1=1=0|2=1=1=0|3=1=1=0|4=1=1=0|6=1=0=0", "CL_WORLD_CONFLICT_SMALL_GROUP_NUM_LIMIT": "1", "CL_WORLD_CONFLICT_DAILY_TASK_REWARD": "501:101000=20;502:101000=40;503:101000=60"}
	out := []any{}
	// The local ladder has one participating role. Advertised rewards and the
	// transactional settlement use the same constants; no offline-day accrual.
	// The reward preview iterates every original group, even when the role is
	// in group one. Local rewards are identical across these display groups.
	for group := 1; group <= 6; group++ {
		values[fmt.Sprintf("CL_WORLD_CONFLICT_DAILY_AWARD_G%d", group)] = fmt.Sprintf("1-99999999:1#101000=%d", worldDailyReward)
		values[fmt.Sprintf("CL_WORLD_CONFLICT_WEEKLY_AWARD_G%d", group)] = fmt.Sprintf("1-99999999:1#101000=%d", worldWeeklyReward)
	}
	values["CL_WORLD_CONFLICT_WEEKLY_AWARD_SUPREMACY"] = fmt.Sprintf("1-99999999:1#101000=%d", worldSeasonReward)
	// Matches virtualFightUtil enemy rosters and Mod 503's 306 unlock boundary.
	values["CL_FIRST_CHARGE_GUIDE_MISSION_LIST"] = "206|306"
	for key, value := range values {
		out = append(out, map[string]any{"key": key, "value": value})
	}
	out = append(out, e.GradeBackendConfigs()...)
	out = append(out, e.LycheeBackendConfigs()...)
	return out
}
