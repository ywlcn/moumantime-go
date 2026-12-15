package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type UnionBossRecord struct {
	ID         int64 `json:"id" msgpack:"id"`
	Index      int64 `json:"index" msgpack:"index"`
	AwardID    int64 `json:"awardId" msgpack:"awardId"`
	AwardCount int64 `json:"awardCount" msgpack:"awardCount"`
}
type UnionBossBox struct {
	UnionID     int64             `json:"unionId" msgpack:"unionId"`
	StageTid    int64             `json:"stageTid" msgpack:"stageTid"`
	TriggerTime int64             `json:"triggerTime" msgpack:"triggerTime"`
	EndTime     int64             `json:"endTime" msgpack:"endTime"`
	TriggerID   int64             `json:"triggerId" msgpack:"triggerId"`
	Count       int64             `json:"count" msgpack:"count"`
	RewardCount int64             `json:"rewardCount" msgpack:"rewardCount"`
	Records     []UnionBossRecord `json:"recordList" msgpack:"recordList"`
	RoleIDs     []int64           `json:"roleIdList" msgpack:"roleIdList"`
	Eligible    map[int64]bool    `json:"eligible" msgpack:"-"`
}
type UnionBossState struct {
	Day, Mile, LeftHP int64
	Boxes             map[int64]*UnionBossBox
	Fights            map[int64]int64
}

func (e *Engine) unionBossStages() []gameconfig.Row {
	rows := []gameconfig.Row{}
	for _, row := range e.Config.Tables["FightBossDamage"] {
		if row.N("boss") == e.Config.Constants.N("UNION_BOSS_TID") {
			rows = append(rows, row)
		}
	}
	return rows
}
func (e *Engine) unionBossDay(g *UnionData) {
	day := (e.Sec() + 28800) / 86400
	if g.Boss != nil && g.Boss.Day == day {
		return
	}
	g.Boss = &UnionBossState{Day: day, Boxes: map[int64]*UnionBossBox{}, Fights: map[int64]int64{}}
	rows := e.unionBossStages()
	if len(rows) > 0 {
		g.Boss.LeftHP = rows[0].N("hp")
	}
}
func (e *Engine) unionBossOpen() bool {
	day := (e.Sec()+28800)/86400 + 1
	weekday := (day+2)%7 + 1
	sec := (e.Sec() + 28800) % 86400
	for _, v := range e.Config.Constants.A("UNION_BOSS_START_DAY") {
		if gameconfig.Number(v) == weekday {
			return sec >= e.Config.Constants.N("UNION_BOSS_FIGHT_START_TIME") && sec < e.Config.Constants.N("UNION_BOSS_FIGHT_END_TIME")
		}
	}
	return false
}
func (e *Engine) projectUnionBoss(r *storage.Role, g *UnionData) {
	day := (e.Sec() + 28800) / 86400
	if state(r)["union-boss:day"] != day {
		state(r)["union-boss:day"] = day
		r.Set(1111, 0)
		r.Set(3111, 0)
		r.Set(5111, 0)
		for _, row := range e.Config.Tables["UnionBossDmgAward"] {
			r.Set(Key(4111, row.N("tid")), false)
		}
	}
	r.Set(28052, 0)
	r.Set(29052, 0)
	r.Set(30052, 0)
	r.Set(35052, 0)
	r.Set(36052, 0)
	for _, row := range e.Config.Tables["UnionBossStage"] {
		r.Set(Key(10111, row.N("tid")), false)
	}
	if g == nil {
		return
	}
	e.unionBossDay(g)
	if g.BossWeek == ((e.Sec()+28800)/86400+3)/7 {
		r.Set(35052, g.BossWeekDamage)
	}
	r.Set(28052, g.Boss.Mile)
	r.Set(29052, g.Boss.LeftHP)
	r.Set(30052, len(g.Boss.Boxes))
	for tid, box := range g.Boss.Boxes {
		r.Set(Key(10111, tid), e.unionBossBoxLeft(box, r.ID) > 0)
	}
}
func (e *Engine) unionBossBoxLeft(b *UnionBossBox, id int64) int64 {
	if b == nil || !b.Eligible[id] || e.Sec() >= b.EndTime {
		return 0
	}
	limit := int64(1)
	if b.TriggerID == id {
		limit = 2
	}
	for _, r := range b.Records {
		if r.ID == id {
			limit--
		}
	}
	return max(0, min(limit, b.Count-int64(len(b.Records))))
}
func (e *Engine) unionBossBoxView(b *UnionBossBox, id int64) UnionBossBox {
	v := *b
	v.RewardCount = e.unionBossBoxLeft(b, id)
	v.Eligible = nil
	v.Records = append([]UnionBossRecord{}, b.Records...)
	for i := range v.Records {
		if v.Records[i].AwardID%100000 == 13005 {
			v.Records[i].AwardID /= 100000
		}
	}
	v.RoleIDs = make([]int64, 0, len(b.Eligible))
	for roleID, eligible := range b.Eligible {
		if eligible {
			v.RoleIDs = append(v.RoleIDs, roleID)
		}
	}
	sort.Slice(v.RoleIDs, func(i, j int) bool { return v.RoleIDs[i] < v.RoleIDs[j] })
	return v
}

func (e *Engine) unionBossCommand(g *UnionData, roles map[string]*storage.Role, r *storage.Role, op string, args map[string]any) (any, error) {
	if Get(r, Key(2004, 2031)) == 0 {
		return nil, Deny("union boss locked")
	}
	e.unionBossDay(g)
	e.projectUnionBoss(r, g)
	switch op {
	case "getBoxAwardList":
		list := []UnionBossBox{}
		for _, row := range e.Config.Tables["UnionBossStage"] {
			if b := g.Boss.Boxes[row.N("tid")]; b != nil {
				list = append(list, e.unionBossBoxView(b, r.ID))
			}
		}
		return list, nil
	case "getBoxAwardInfo":
		b := g.Boss.Boxes[gameconfig.Number(args["stageTid"])]
		if b == nil {
			return nil, Deny("union boss box unavailable")
		}
		return e.unionBossBoxView(b, r.ID), nil
	case "gainBoxAward":
		return e.unionBossClaimBox(g, r, gameconfig.Number(args["stageTid"]), gameconfig.Number(args["index"]))
	case "oneKeyGainBox":
		if Get(r, Key(2004, 2032)) == 0 {
			return nil, Deny("one-key box locked")
		}
		out := []any{}
		for _, row := range e.Config.Tables["UnionBossStage"] {
			b := g.Boss.Boxes[row.N("tid")]
			for e.unionBossBoxLeft(b, r.ID) > 0 {
				index := int64(1)
				for ; index <= b.Count; index++ {
					used := false
					for _, v := range b.Records {
						if v.Index == index {
							used = true
							break
						}
					}
					if !used {
						break
					}
				}
				v, err := e.unionBossClaimBox(g, r, b.StageTid, index)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
		}
		if len(out) == 0 {
			return nil, Deny("no union boss boxes remaining")
		}
		return out, nil
	case "gainDmgAward":
		a := NewAward()
		claimed := false
		for _, row := range e.Config.Tables["UnionBossDmgAward"] {
			if Get(r, 3111) >= row.N("damage") && Get(r, Key(4111, row.N("tid"))) == 0 {
				if err := e.grantLists(r, a, row.A("awards"), row.A("counts")); err != nil {
					return nil, err
				}
				r.Set(Key(4111, row.N("tid")), true)
				claimed = true
			}
		}
		if !claimed {
			return nil, Deny("no union boss damage award")
		}
		return a, nil
	case "fight":
		return e.unionBossFight(g, roles, r)
	}
	return nil, Deny("invalid union boss operation")
}
func (e *Engine) unionBossClaimBox(g *UnionData, r *storage.Role, tid, index int64) (any, error) {
	b := g.Boss.Boxes[tid]
	if e.unionBossBoxLeft(b, r.ID) == 0 || index < 1 || index > b.Count {
		return nil, Deny("union boss box unavailable")
	}
	for _, old := range b.Records {
		if old.Index == index {
			return nil, Deny("union boss box already opened")
		}
	}
	// Local allocation: one rare box (index 1), remaining boxes use the normal
	// original reward pack. Membership and claim quotas are snapshotted on unlock.
	pack := e.Config.Constants.N("UNION_BOSS_SMALL_BOX_AWARD")
	if index == 1 {
		pack = e.Config.Constants.N("UNION_BOSS_BIG_BOX_AWARD")
	}
	a := NewAward()
	if err := e.DrawPack(r, a, pack, 0); err != nil {
		return nil, err
	}
	if len(a.IDs) != 1 || len(a.Counts) != 1 {
		return nil, fmt.Errorf("union boss box pack must contain one award")
	}
	// Award payloads use attribute IDs; box records use raw item IDs.
	record := UnionBossRecord{r.ID, index, a.IDs[0] / 100000, a.Counts[0]}
	b.Records = append(b.Records, record)
	r.Set(5111, Get(r, 5111)+1)
	return map[string]any{"award": a, "record": record, "bigAward": index == 1}, nil
}

func (e *Engine) unionBossFight(g *UnionData, roles map[string]*storage.Role, r *storage.Role) (any, error) {
	if !e.unionBossOpen() || Get(r, 1111) >= e.Config.Constants.N("UNION_BOSS_COUNT") {
		return nil, Deny("union boss challenge unavailable")
	}
	rows := e.unionBossStages()
	if len(rows) == 0 {
		return nil, Deny("union boss stages unavailable")
	}
	name, _ := r.Attributes["7001"].(string)
	own := battle.Team{RoleID: r.ID, Name: name, Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
	attackRate, hpRate, threshold := int64(1000), int64(1000), int64(0)
	for _, stage := range e.Config.Tables["UnionBossStage"] {
		if g.Boss.Mile >= threshold {
			if stage.N("buff_attr") == 1 {
				attackRate += stage.N("buff_rate")
			}
			if stage.N("buff_attr") == 2 {
				hpRate += stage.N("buff_rate")
			}
		}
		threshold += stage.N("mile")
	}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		id := Get(r, Key(1024, slot.N("tid")))
		if id == 0 {
			continue
		}
		if Get(r, Key(1022, id)) == 0 {
			return nil, Deny("giant not owned")
		}
		if err := e.Require(r, slot["need_con"], 0); err != nil {
			return nil, err
		}
		giant, err := e.combatGiant(r, id, slot.N("tid"))
		if err != nil {
			return nil, err
		}
		giant.Attack = giant.Attack * attackRate / 1000
		giant.HP = giant.HP * hpRate / 1000
		giant.MaxHP = giant.HP
		own.Giants = append(own.Giants, giant)
		own.HP += giant.HP
		own.Attack += giant.Attack
	}
	if len(own.Giants) == 0 {
		return nil, Deny("deploy giants first")
	}
	if err := e.companionTeam(r, &own); err != nil {
		return nil, err
	}
	start := g.Boss.Mile
	left := g.Boss.LeftHP
	// Completed routes remain challengeable for personal damage rewards.
	idx := min(start, int64(len(rows)-1))
	if left <= 0 {
		left = rows[idx].N("hp")
	}
	hp := left
	for i := idx + 1; i < int64(len(rows)); i++ {
		hp += rows[i].N("hp")
	}
	// The client repeats the final health bar after reaching the last mile.
	hp += rows[len(rows)-1].N("hp") * 50
	enemy := battle.Team{BossTid: e.Config.Constants.N("UNION_BOSS_TID"), Params: []int64{left, start}, Giants: []battle.Giant{}, HP: min(int64(1e15), hp), Attack: rows[idx].N("attack")}
	result, err := battle.RunRounds(e.Config, own, enemy, r.ID^e.Sec()^Get(r, 6111), int(e.Config.Constants.N("UNION_BOSS_FIGHT_ROUND_MAX")))
	if err != nil {
		return nil, err
	}
	damage := result.Damage
	remaining := damage
	for remaining >= left && g.Boss.Mile < int64(len(rows)) {
		remaining -= left
		g.Boss.Mile++
		left = rows[min(g.Boss.Mile, int64(len(rows)-1))].N("hp")
	}
	// Once the final mile is reached the client repeats the last health bar.
	// Preserve the remainder rather than pinning every later fight to 1 HP.
	if g.Boss.Mile == int64(len(rows)) && remaining >= left {
		remaining %= left
	}
	g.Boss.LeftHP = max(1, left-remaining)
	threshold = 0
	for _, stage := range e.Config.Tables["UnionBossStage"] {
		tid := stage.N("tid")
		if threshold > start && threshold <= g.Boss.Mile && g.Boss.Boxes[tid] == nil {
			eligible := map[int64]bool{}
			for id := range g.Members {
				eligible[id] = true
			}
			g.Boss.Boxes[tid] = &UnionBossBox{UnionID: g.ID, StageTid: tid, TriggerTime: e.Sec(), EndTime: (g.Boss.Day+1)*86400 - 28800, TriggerID: r.ID, Count: int64(len(eligible) + 1), Records: []UnionBossRecord{}, Eligible: eligible}
		}
		threshold += stage.N("mile")
	}
	r.Set(1111, Get(r, 1111)+1)
	r.Set(2111, e.Sec())
	r.Set(3111, Get(r, 3111)+damage)
	r.Set(6111, Get(r, 6111)+1)
	r.Set(8111, max(Get(r, 8111), damage))
	if g.Boss.Fights == nil {
		g.Boss.Fights = map[int64]int64{}
	}
	g.Boss.Fights[r.ID] = e.Sec()
	week := ((e.Sec()+28800)/86400 + 3) / 7
	if g.BossWeek != week {
		g.BossWeek, g.BossWeekDamage = week, 0
	}
	g.BossWeekDamage += damage
	for _, member := range roles {
		if _, ok := g.Members[member.ID]; ok {
			e.projectUnionBoss(member, g)
		}
	}
	return map[string]any{"result": map[string]any{"win": result.Win, "type": 5, "round": result.Round, "report": result.Report, "reportId": result.ReportID, "damage": damage}, "addMile": g.Boss.Mile - start}, nil
}

func (e *Engine) UnionBossFightRecords(shared, actor *storage.Role) (any, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("not in a union")
	}
	out := []any{}
	if g.Boss == nil || g.Boss.Day != (e.Sec()+28800)/86400 {
		return out, nil
	}
	for id, at := range g.Boss.Fights {
		if _, ok := g.Members[id]; ok {
			out = append(out, map[string]any{"roleId": id, "fightTime": at})
		}
	}
	return out, nil
}
