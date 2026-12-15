package gameplay

import (
	"encoding/json"

	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// Local holy-pillar rule: one real guild boss per activity day, three guild
// attacks, one energy per attack, one jade for the killer and one claimable
// jade per actual attacker. This is deliberately separate from map guardians.
type WonderlandBoss struct {
	ExpiredNotified                                                               bool
	Day, Monster, HP, Damage, Power, Created, LastAttack, DeadAt, Killer, Attacks int64
	Eligible                                                                      map[int64]string
	Contributions                                                                 map[int64]int64
	Claimed                                                                       map[int64]bool
}

func (p *WonderlandRealtimePush) refreshBoss(e *Engine, world, actor *storage.Role, g *WonderlandGroup) (int, any, error) {
	b := g.BossDays[p.Day]
	if b == nil || b.Monster != p.Boss {
		return 0, nil, nil
	}
	if p.OpCode == 28888 {
		battle, err := readPrivate[*WonderlandBattle](actor, wonderBattleKey)
		if err != nil {
			return 0, nil, err
		}
		_, end, _ := e.activityPeriod()
		if battle == nil || !battle.Entered || battle.Boss != p.Boss || battle.BossDay != p.Day || battle.Group != p.Group || battle.Period != p.Period || e.wonderBossDay() == p.Day && e.Sec() < end {
			return 0, nil, nil
		}
		return 28888, map[string]any{}, nil
	}
	if e.wonderBossDay() != p.Day {
		return 0, nil, nil
	}
	if p.OpCode == 28886 {
		return 28886, map[string]any{"bossData": b.monster(), "bossNum": int64(1), "lastBossDeadTime": b.DeadAt * 1000}, nil
	}
	if p.OpCode == 28887 {
		if b.DeadAt == 0 {
			return 0, nil, nil
		}
		return 28887, map[string]any{"killBossRecord": b.record(g)}, nil
	}
	if p.OpCode == 28885 {
		battle, err := readPrivate[*WonderlandBattle](actor, wonderBattleKey)
		if err != nil {
			return 0, nil, err
		}
		if battle == nil || !battle.Entered || battle.Boss != b.Monster || battle.BossDay != b.Day || battle.Group != p.Group || battle.Period != p.Period || b.Damage != p.Damage {
			return 0, nil, nil
		}
		return 28885, map[string]any{"attackResult": []any{map[string]any{"monsterId": b.Monster, "allBlood": b.HP, "reBlood": b.Damage, "attackUserId": p.Source, "attackUserUnionId": g.Union, "attackTime": b.LastAttack * 1000, "canBattleCount": int64(3), "battleCount": b.Attacks, "unionTotalDamage": b.Damage}}}, nil
	}
	return 0, nil, nil
}

// Bounded world tick: expires old entered battlefields and creates at most 64
// new daily encounters from already enrolled guilds, without loading players.
func (e *Engine) WonderlandBossAdvance(world *storage.Role) (map[string][]*WonderlandRealtimePush, error) {
	out := map[string][]*WonderlandRealtimePush{}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil || book == nil {
		return out, err
	}
	period, end, _ := e.activityPeriod()
	if book.Period != period {
		return out, nil
	}
	names := []string{}
	for name := range book.Groups {
		names = append(names, name)
	}
	sort.Strings(names)
	changed := false
	created := 0
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		g := book.Groups[name]
		if g == nil || g.Union <= 0 {
			continue
		}
		guild := unions.Guilds[g.Union]
		if guild == nil {
			continue
		}
		for day, b := range g.BossDays {
			if b == nil || b.ExpiredNotified || day == e.wonderBossDay() && e.Sec() < end {
				continue
			}
			b.ExpiredNotified = true
			changed = true
			for id, account := range g.Members {
				if guild.Members[id].Account != account {
					continue
				}
				out[account] = append(out[account], &WonderlandRealtimePush{World: world.Account, Group: name, Period: period, Server: g.Server, Audience: id, OpCode: 28888, Boss: b.Monster, Day: day})
			}
		}
		if created >= 64 {
			continue
		}
		fresh, er := e.wonderEnsureBoss(g, guild)
		if er != nil {
			return nil, er
		}
		if fresh {
			created++
			changed = true
			b := g.BossDays[e.wonderBossDay()]
			for id, account := range g.Members {
				if guild.Members[id].Account != account {
					continue
				}
				out[account] = append(out[account], &WonderlandRealtimePush{World: world.Account, Group: name, Period: period, Server: g.Server, Audience: id, OpCode: 28886, Boss: b.Monster, Day: b.Day})
			}
		}
	}
	if changed {
		err = writePrivate(world, wonderWorldKey, book)
	}
	return out, err
}

func (e *Engine) wonderBossDay() int64 {
	p, _, _ := e.activityPeriod()
	return (e.Sec()+28800)/86400 - (p+86400+28800)/86400
}
func (e *Engine) wonderBossID() int64 {
	id := int64(0)
	for _, r := range e.Config.Tables["WonderlandMonster"] {
		if r.N("type") == 3 && (id == 0 || r.N("tid") < id) {
			id = r.N("tid")
		}
	}
	return id
}
func (e *Engine) WonderlandBossParams() map[string]string {
	return map[string]string{"HSISLAND_HOLY_PILLARS_BOSS_TIME": "0|24", "HSISLAND_HOLY_PILLARS_BOSS_ORDER": strconv.FormatInt(e.wonderBossID(), 10), "BOSS_UNION_MEMBER_NUM": "4096", "ENERGY_COST_TO_CHALLENGE_COUNT": "0=3"}
}
func (b *WonderlandBoss) monster() any {
	return map[string]any{"monsterId": b.Monster, "allBlood": b.HP, "blood": b.HP - b.Damage, "reBlood": b.Damage, "createTime": b.Created * 1000, "dead": b.DeadAt > 0}
}

func (e *Engine) WonderlandBossTimerNeeded(world *storage.Role) (bool, error) {
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil || book == nil {
		return false, err
	}
	p, end, _ := e.activityPeriod()
	if book.Period != p {
		return false, nil
	}
	day := e.wonderBossDay()
	unions, err := ReadUnions(world)
	if err != nil {
		return false, err
	}
	for _, g := range book.Groups {
		if g == nil || g.Union <= 0 {
			continue
		}
		guild := unions.Guilds[g.Union]
		if guild == nil {
			continue
		}
		for d, b := range g.BossDays {
			if b != nil && !b.ExpiredNotified && (d != day || e.Sec() >= end) {
				return true, nil
			}
		}
		if day >= 0 && day <= 30 && e.Sec() >= p+86400 && e.Sec() < end && g.BossDays[day] == nil {
			for id, account := range g.Members {
				if g.PvpPowers[id] > 0 && guild.Members[id].Account == account {
					return true, nil
				}
			}
		}
	}
	return false, nil
}
func (b *WonderlandBoss) members(g *WonderlandGroup) []any {
	ids := []int64{}
	for id := range b.Eligible {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rows := []any{}
	for _, id := range ids {
		rows = append(rows, map[string]any{"userId": id, "power": g.PvpPowers[id], "score": b.Contributions[id], "pos": int64(1)})
	}
	return rows
}
func (b *WonderlandBoss) record(g *WonderlandGroup) any {
	return map[string]any{"monsterId": b.Monster, "killUserId": b.Killer, "killUserUnionId": g.Union, "myUnionRank": int64(1), "myUnionDamage": b.Damage, "todayScore": int64(1), "todayRank": int64(1), "score": int64(1), "boatLevel": g.Level, "bossMember": b.members(g)}
}

func (e *Engine) wonderEnsureBoss(g *WonderlandGroup, guild *UnionData) (bool, error) {
	day := e.wonderBossDay()
	p, end, _ := e.activityPeriod()
	if g.Union <= 0 || guild == nil || guild.ID != g.Union || day < 0 || day > 30 || e.Sec() < p+86400 || e.Sec() >= end {
		return false, nil
	}
	if g.BossDays == nil {
		g.BossDays = map[int64]*WonderlandBoss{}
	}
	if g.BossDays[day] != nil {
		return false, nil
	}
	id := e.wonderBossID()
	if id <= 0 {
		return false, Deny("wonderland holy-pillar configuration unavailable")
	}
	power := int64(0)
	eligible := map[int64]string{}
	for uid, account := range g.Members {
		if guild.Members[uid].Account != account {
			continue
		}
		v := g.PvpPowers[uid]
		if v > 0 {
			if power > 9007199254740991/3-v {
				return false, Deny("wonderland boss power overflow")
			}
			power += v
			eligible[uid] = account
		}
	}
	if power <= 0 {
		return false, nil
	}
	g.BossDays[day] = &WonderlandBoss{Day: day, Monster: id, HP: power * 3, Power: power, Created: e.Sec(), Eligible: eligible, Contributions: map[int64]int64{}, Claimed: map[int64]bool{}}
	return true, nil
}

func (e *Engine) wonderBossFoundation(world, actor *storage.Role, out map[string]any) error {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil || u == nil {
		return err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil || book == nil {
		return err
	}
	g := book.Groups[u.Group]
	if g == nil {
		return nil
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return err
	}
	changed, err := e.wonderEnsureBoss(g, unions.Guilds[g.Union])
	if err != nil {
		return err
	}
	if b := g.BossDays[e.wonderBossDay()]; b != nil && b.DeadAt == 0 && g.PvpPowers[actor.ID] > 0 && b.Eligible[actor.ID] != actor.Account {
		guild := unions.Guilds[g.Union]
		if guild != nil && guild.Members[actor.ID].Account == actor.Account {
			b.Eligible[actor.ID] = actor.Account
			changed = true
		}
	}
	if changed {
		if err = writePrivate(world, wonderWorldKey, book); err != nil {
			return err
		}
	}
	b := g.BossDays[e.wonderBossDay()]
	records := []any{}
	out["killBossRecord"] = records
	out["bossNum"] = int64(0)
	out["lastBossDeadTime"] = int64(0)
	if b != nil {
		out["bossData"] = b.monster()
		out["bossNum"] = int64(1)
		out["lastBossDeadTime"] = b.DeadAt * 1000
		if b.DeadAt > 0 {
			out["killBossRecord"] = []any{b.record(g)}
		}
		if data, ok := out["userData"].(map[string]any); ok {
			data["bossNum"] = int64(1)
			data["lastBossDeadTime"] = b.DeadAt * 1000
		}
	}
	return nil
}

func (e *Engine) wonderBossCommand(world, actor *storage.Role, op string, kind, target int64, old *WonderlandBattle) (any, any, error) {
	if op != "battleFieldEnter" && op != "battleFieldData" && op != "battleFieldOperate" {
		return nil, nil, Deny("invalid wonderland holy-pillar command")
	}
	initial, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, nil, err
	}
	p, _, _ := e.activityPeriod()
	if initial == nil || !initial.Entered || initial.Period != p {
		return nil, nil, Deny("wonderland not entered")
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, nil, err
	}
	guild := unions.ForRole(actor.ID)
	if guild == nil || guild.ID != initial.Union || guild.Members[actor.ID].Account != actor.Account {
		return nil, nil, Deny("wonderland boss membership changed")
	}
	foundation, err := e.WonderlandFoundation(world, actor, "getUserData", 819)
	if err != nil {
		return nil, nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, nil, err
	}
	if _, err = e.WonderlandRosterAccounts(world, actor); err != nil {
		return nil, nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, nil, err
	}
	g := book.Groups[u.Group]
	b := g.BossDays[e.wonderBossDay()]
	if b == nil || g.Union <= 0 {
		return nil, nil, Deny("wonderland holy-pillar unavailable")
	}
	if op == "battleFieldEnter" {
		if kind != 2 || target != b.Monster || b.DeadAt > 0 {
			return nil, nil, Deny("invalid wonderland holy-pillar entry")
		}
		old = &WonderlandBattle{Period: u.Period, Group: u.Group, Floor: wonderFloorID(u), Island: u.Island, Entered: true, Boss: b.Monster, BossDay: b.Day}
		if err = writePrivate(actor, wonderBattleKey, old); err != nil {
			return nil, nil, err
		}
	}
	if old == nil || !old.Entered || old.Period != u.Period || old.Group != u.Group || old.Boss != b.Monster || old.BossDay != b.Day {
		return nil, nil, Deny("wonderland holy-pillar not entered")
	}
	award := NewAward()
	damage := int64(0)
	if op == "battleFieldOperate" {
		if kind != 1 || target != b.Monster || b.DeadAt > 0 || b.Attacks >= 3 || e.Sec() <= b.LastAttack || b.Eligible[actor.ID] != actor.Account {
			return nil, nil, Deny("wonderland holy-pillar attack unavailable")
		}
		if err = e.WonderlandRecoverItem(actor); err != nil {
			return nil, nil, err
		}
		if err = Spend(actor, 170120, 1); err != nil {
			return nil, nil, err
		}
		damage = b.Power
		if damage > b.HP-b.Damage {
			damage = b.HP - b.Damage
		}
		b.Damage += damage
		b.Attacks++
		b.LastAttack = e.Sec()
		b.Contributions[actor.ID] += damage
		if b.Damage == b.HP {
			b.DeadAt = e.Sec()
			b.Killer = actor.ID
			if err = e.Grant(actor, award, 101000, 1); err != nil {
				return nil, nil, err
			}
		}
		if err = writePrivate(world, wonderWorldKey, book); err != nil {
			return nil, nil, err
		}
	}
	row := map[string]any{"unionUid": g.Union, "unionId": g.Union, "damage": b.Damage, "power": b.Power, "rank": int64(1), "boatLevel": g.Level, "bossMember": b.members(g), "attackTime": b.LastAttack * 1000}
	out := map[string]any{"battleField": map[string]any{"monsterData": b.monster()}, "monsterData": b.monster(), "bossMember": b.members(g), "canBattleCount": int64(3), "battleCount": b.Attacks, "myUnionData": row, "power": b.Power, "unionData": []any{row}, "userData": foundation.(map[string]any)["userData"], "battleResult": map[string]any{"damage": damage}, "rewardData": map[string]any{"reward": award, "score": int64(0), "keyNum": int64(0)}}
	return out, nil, nil
}

// Rank/reward scope is the local guild encounter; it never claims cross-guild
// competition or credits a player who did not actually attack this boss.
func (e *Engine) WonderlandBossRank(world, actor *storage.Role, day int64) (*ActivityRankListResult, error) {
	g, b, err := e.wonderBossForDay(world, actor, day)
	if err != nil {
		return nil, err
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null", RankList: `{"rankInfo":[]}`}}
	if b == nil || b.Damage <= 0 {
		return out, nil
	}
	u, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	guild := u.Guilds[g.Union]
	if guild == nil {
		return out, nil
	}
	score := int64(0)
	if b.DeadAt > 0 {
		score = 1
	}
	row := map[string]any{"rank": int64(1), "baseData": map[string]any{"unionId": g.Union, "name": guild.Name, "flag": guild.Flag, "serverId": g.Server, "trophies": []any{}, "medalType": []any{}}, "masterId": guild.Leader, "fightValue": b.Damage, "score": score, "value": strconv.FormatInt(score, 10)}
	raw, _ := json.Marshal(row)
	list, _ := json.Marshal(map[string]any{"rankInfo": []any{row}})
	out.RankMsg.RankList = string(list)
	out.RankMsg.MyRankMsg = string(raw)
	out.RankMsg.MyRank = 1
	out.RankMsg.MyValue = strconv.FormatInt(score, 10)
	return out, nil
}
func (e *Engine) wonderBossForDay(world, actor *storage.Role, day int64) (*WonderlandGroup, *WonderlandBoss, error) {
	p, _, show := e.activityPeriod()
	if day < 0 || day > 30 || day > e.wonderBossDay() || e.Sec() >= show {
		return nil, nil, Deny("invalid wonderland boss day")
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, nil, err
	}
	if u == nil || u.Period != p || book == nil || book.Period != p || book.Groups[u.Group] == nil {
		return nil, nil, Deny("wonderland boss history unavailable")
	}
	g := book.Groups[u.Group]
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, nil, err
	}
	guild := unions.ForRole(actor.ID)
	if guild == nil || guild.ID != g.Union || guild.Members[actor.ID].Account != actor.Account {
		return nil, nil, Deny("wonderland boss membership changed")
	}
	return g, g.BossDays[day], nil
}
func (e *Engine) WonderlandBossReward(world, actor *storage.Role, day int64, claim bool) (any, error) {
	_, b, err := e.wonderBossForDay(world, actor, day)
	if err != nil {
		return nil, err
	}
	eligible := b != nil && b.DeadAt > 0 && b.Contributions[actor.ID] > 0 && b.Eligible[actor.ID] == actor.Account
	got := b != nil && b.Claimed[actor.ID]
	rank := int64(0)
	if eligible {
		rank = 1
	}
	if !claim {
		return map[string]any{"myRank": rank, "myValue": rank, "reward": got, "param": strconv.FormatInt(day, 10)}, nil
	}
	if !eligible || got {
		return nil, Deny("wonderland boss reward unavailable")
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, 1); err != nil {
		return nil, err
	}
	b.Claimed[actor.ID] = true
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	book.Groups[u.Group].BossDays[day] = b
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, 819*10000+1613), true)
	return award, nil
}

func WonderlandBossRankConfigs() []any {
	return []any{map[string]any{"activityId": 819, "id": 16121, "type": 1612, "title": "圣柱积分", "desc": "", "rewards": "170122=1", "masterRewards": "170122=1", "params": "1|1|0|0"}, map[string]any{"activityId": 819, "id": 16131, "type": 1613, "title": "圣柱奖励", "desc": "", "rewards": "101000=1", "masterRewards": "101000=1", "params": "1|1|0|0"}}
}
