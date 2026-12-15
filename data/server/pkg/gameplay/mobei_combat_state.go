package gameplay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local rules v1, snapshotted with the first real signup. Never reprice history.
type MobeiRules struct{ Version, Item, WinPersonal, LosePersonal, WinUnion, LoseUnion, Attempts, Fights, Lives int64 }
type MobeiTeam struct {
	Team                  battle.Team
	Bonuses, EnemyBonuses map[int64]int64
	Passives              []bool
}
type MobeiOutcome struct {
	battle.Result
	SelfHP   int64 `json:"selfHp" msgpack:"selfHp"`
	TargetHP int64 `json:"targetHp" msgpack:"targetHp"`
}
type MobeiPending struct {
	ID                                           string
	Actor, Target, Slot, Version, Points, Reward int64
	ActorVersion, BuffCount                      int64
	Result                                       MobeiOutcome
	Committed, Direct                            bool
	Player                                       MobeiPlayer
}
type MobeiActor struct {
	Tries, Fights, Score int64
	Pending              *MobeiPending
	Last                 *MobeiPending
	Reports              []MobeiPending
	Revealed             map[int64]bool
	Claimed              bool
	Settlement           *MobeiSettlement
}
type MobeiSettlement struct {
	MyScore    int64  `json:"myScore" msgpack:"myScore"`
	EnemyScore int64  `json:"enemyScore" msgpack:"enemyScore"`
	Win        bool   `json:"win" msgpack:"win"`
	Award      *Award `json:"award" msgpack:"award"`
}
type MobeiCombat struct {
	Rules    MobeiRules
	Teams    map[int64]MobeiTeam
	Actors   map[int64]*MobeiActor
	Versions map[int64]int64
	Sequence int64
}

func (e *Engine) mobeiRules() MobeiRules {
	return MobeiRules{1, 101000, 1, 0, 2, 1, e.Config.Constants.N("MO_BEI_TRY_FIGHT_COUNT"), e.Config.Constants.N("MO_BEI_FIGHT_COUNT"), e.Config.Constants.N("MO_BEI_HP_COUNT")}
}
func mobeiActor(c *MobeiCombat, id int64) *MobeiActor {
	if c.Actors[id] == nil {
		c.Actors[id] = &MobeiActor{Reports: []MobeiPending{}, Revealed: map[int64]bool{}}
	}
	if c.Actors[id].Revealed == nil {
		c.Actors[id].Revealed = map[int64]bool{}
	}
	return c.Actors[id]
}
func (e *Engine) mobeiCapture(d *MobeiDay, r *storage.Role) error {
	if d.Combat == nil {
		d.Combat = &MobeiCombat{Rules: e.mobeiRules(), Teams: map[int64]MobeiTeam{}, Actors: map[int64]*MobeiActor{}, Versions: map[int64]int64{}}
	}
	c := d.Combat
	team := battle.Team{RoleID: r.ID, Name: fmt.Sprint(r.Attributes["7001"]), Bonuses: e.godhoodBattleBonuses(r), Skills: e.combinationCombatSkills(r)}
	seen := map[int64]bool{}
	for _, slot := range e.Config.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		id := Get(r, Key(1024, slot.N("tid")))
		if id == 0 {
			continue
		}
		if seen[id] || Get(r, Key(1022, id)) == 0 {
			return Deny("invalid mobei formation ownership")
		}
		seen[id] = true
		if err := e.Require(r, slot["need_con"], 0); err != nil {
			return err
		}
		g, err := e.combatGiant(r, id, slot.N("tid"))
		if err != nil {
			return err
		}
		team.Giants = append(team.Giants, g)
		team.Attack += g.Attack
		team.HP += g.HP
	}
	if len(team.Giants) == 0 {
		return Deny("empty mobei formation")
	}
	if err := e.companionTeam(r, &team); err != nil {
		return err
	}
	for slot := int64(1); slot <= 3; slot++ {
		if id := Get(r, Key(3122, slot)); id > 0 {
			for _, raw := range e.Config.Get("Ploy", id).A("fight_skill") {
				team.Skills = append(team.Skills, battle.ExtraSkill{Tid: gameconfig.Number(raw), Level: Get(r, Key(2122, slot)), Passive: true})
			}
		}
	}
	team.MaxHP = team.HP
	passives := []bool{}
	for _, skill := range team.Skills {
		passives = append(passives, skill.Passive)
	}
	c.Teams[r.ID] = MobeiTeam{team, team.Bonuses, team.EnemyBonuses, passives}
	c.Versions[r.ID]++
	return nil
}
func mobeiRestore(t MobeiTeam) battle.Team {
	t.Team.Bonuses = t.Bonuses
	t.Team.EnemyBonuses = t.EnemyBonuses
	t.Team.Skills = append([]battle.ExtraSkill(nil), t.Team.Skills...)
	for i, p := range t.Passives {
		if i < len(t.Team.Skills) {
			t.Team.Skills[i].Passive = p
		}
	}
	return t.Team
}
func mobeiFind(d *MobeiDay, id int64) *MobeiUnion {
	for _, u := range d.Unions {
		if u != nil {
			if _, ok := u.Members[id]; ok {
				return u
			}
		}
	}
	return nil
}
func mobeiValid(u *MobeiUnion, g *UnionData, r *storage.Role, roles map[string]*storage.Role, day, server int64) bool {
	if u == nil || g == nil || r == nil {
		return false
	}
	old, ok := u.Members[r.ID]
	m := g.Members[r.ID]
	_, valid := mobeiMember(g, r.ID, day, server, roles)
	return ok && valid && old.Account == m.Account && old.Joined == m.Joined
}
func mobeiCombatOp(op string) bool {
	switch op {
	case "useItem", "report", "fight", "fightConfirm", "getFightResultList", "getAwardConfigs", "settleAward", "rank500", "rank501":
		return true
	}
	return false
}
func (e *Engine) mobeiConfig(rules MobeiRules) any {
	rows := []any{}
	for _, union := range []bool{true, false} {
		for _, win := range []bool{true, false} {
			n := rules.LosePersonal
			if win {
				n = rules.WinPersonal
			}
			if union {
				n = rules.LoseUnion
				if win {
					n = rules.WinUnion
				}
			}
			rows = append(rows, map[string]any{"groupType": int64(1), "win": win, "union": union, "idL": []int64{rules.Item}, "countL": []int64{n}})
		}
	}
	return map[string]any{"configList": rows}
}
func mobeiScore(d *MobeiDay, u *MobeiUnion) int64 {
	var n int64
	if d.Combat != nil {
		for id := range u.Players {
			if a := d.Combat.Actors[id]; a != nil {
				n += a.Score
			}
		}
	}
	return n
}
func (e *Engine) mobeiProject(d *MobeiDay, actor *storage.Role, u *MobeiUnion) {
	if d.Combat == nil {
		return
	}
	a := mobeiActor(d.Combat, actor.ID)
	actor.Set(4152, a.Fights)
	actor.Set(11152, a.Tries)
	actor.Set(6152, mobeiScore(d, u))
	if enemy := d.Unions[u.Enemy]; enemy != nil {
		actor.Set(7152, mobeiScore(d, enemy))
	}
	for id := range a.Revealed {
		actor.Set(Key(10152, id), true)
	}
}

func (e *Engine) mobeiProjectWorld(w *MobeiWorld, actor *storage.Role) {
	day, _ := e.MobeiCalendar()
	if state(actor)["mobei:projection-day"] != day {
		for _, key := range []int64{4152, 11152, 6152, 7152} {
			actor.Set(key, 0)
		}
		actor.Set(Key(5152, 141103), 0)
		for _, d := range w.Days {
			if d.Combat != nil {
				if a := d.Combat.Actors[actor.ID]; a != nil {
					for id := range a.Revealed {
						actor.Set(Key(10152, id), false)
					}
				}
			}
		}
		state(actor)["mobei:projection-day"] = day
	}
	pending := false
	for _, d := range w.Days {
		if d.Server != Get(actor, 1061) || d.Combat == nil {
			continue
		}
		u := mobeiFind(d, actor.ID)
		if u == nil || u.Members[actor.ID].Account != actor.Account {
			continue
		}
		if a := d.Combat.Actors[actor.ID]; a != nil && a.Settlement != nil && !a.Claimed {
			pending = true
		}
		if d.Day == day {
			e.mobeiProject(d, actor, u)
		}
	}
	actor.Set(8152, pending)
}

// Local buff interpretation: scale attack and effective health by the configured
// ratio. Normalize surviving defender HP back to its authoritative unbuffed bar.
func mobeiScaleTeam(t battle.Team, ratio int64) (battle.Team, error) {
	scale := func(v int64) (int64, error) {
		if v < 0 || v > 1e15 || ratio < 1 || ratio > 100000 {
			return 0, Deny("mobei combat attributes out of range")
		}
		n := (v/1000)*ratio + (v%1000)*ratio/1000
		if n > 1e15 {
			return 0, Deny("mobei scaled attributes out of range")
		}
		if v > 0 && n == 0 {
			n = 1
		}
		return n, nil
	}
	var err error
	if t.Attack, err = scale(t.Attack); err != nil {
		return t, err
	}
	if t.HP, err = scale(t.HP); err != nil {
		return t, err
	}
	if t.MaxHP, err = scale(t.MaxHP); err != nil {
		return t, err
	}
	t.Giants = append([]battle.Giant(nil), t.Giants...)
	for i := range t.Giants {
		g := &t.Giants[i]
		if g.Attack, err = scale(g.Attack); err != nil {
			return t, err
		}
		if g.HP, err = scale(g.HP); err != nil {
			return t, err
		}
		if g.MaxHP, err = scale(g.MaxHP); err != nil {
			return t, err
		}
	}
	return t, nil
}
func mobeiDebuff(p MobeiPlayer) int64 {
	var list []struct {
		Tid   int64 `json:"buffTid"`
		Count int64 `json:"count"`
	}
	raw, _ := json.Marshal(p.BuffList)
	_ = json.Unmarshal(raw, &list)
	var n int64
	for _, b := range list {
		if b.Tid == 141102 {
			if b.Count < 0 || b.Count > 3 || n > 3-b.Count {
				return -1
			}
			n += b.Count
		}
	}
	return n
}
func mobeiHistoryDay(w *MobeiWorld, d *MobeiDay, actor *storage.Role, op string) *MobeiDay {
	if op != "getFightResultList" && op != "rank500" && op != "rank501" {
		return d
	}
	if preferred := actor.State["mobei:history-day"]; preferred > 0 {
		for _, v := range w.Days {
			if v.Day == preferred && v.Server == Get(actor, 1061) && v.Combat != nil {
				u := mobeiFind(v, actor.ID)
				if u != nil && u.Members[actor.ID].Account == actor.Account {
					return v
				}
			}
		}
	}
	if d != nil && d.Combat != nil {
		return d
	}
	d = nil
	for _, candidate := range w.Days {
		if candidate.Server != Get(actor, 1061) || candidate.Combat == nil {
			continue
		}
		u := mobeiFind(candidate, actor.ID)
		if u == nil || u.Members[actor.ID].Account != actor.Account {
			continue
		}
		if d == nil || candidate.Day > d.Day {
			d = candidate
		}
	}
	return d
}

// Lightweight heartbeat path: only an existing earned/active participant can
// need projection. Read checks do not freeze groups or lock guilds/other roles.
func (e *Engine) MobeiNeedsRefresh(shared, actor *storage.Role) (bool, error) {
	w, err := readPrivate[*MobeiWorld](shared, MobeiSignupKey)
	if err != nil || w == nil {
		return false, err
	}
	participant := false
	for _, d := range w.Days {
		if d.Server == Get(actor, 1061) && d.Combat != nil {
			u := mobeiFind(d, actor.ID)
			if u != nil && u.Members[actor.ID].Account == actor.Account {
				participant = true
				break
			}
		}
	}
	if !participant {
		return false, nil
	}
	b, err := json.Marshal(actor)
	if err != nil {
		return false, err
	}
	var copy storage.Role
	if err = json.Unmarshal(b, &copy); err != nil {
		return false, err
	}
	e.mobeiFinalize(w)
	e.mobeiProjectWorld(w, &copy)
	before, _ := json.Marshal(actor.Attributes)
	after, _ := json.Marshal(copy.Attributes)
	return string(before) != string(after) || actor.State["mobei:projection-day"] != copy.State["mobei:projection-day"], nil
}
func (e *Engine) MobeiRefresh(shared, actor *storage.Role) error {
	w, err := readPrivate[*MobeiWorld](shared, MobeiSignupKey)
	if err != nil || w == nil {
		return err
	}
	e.mobeiFinalize(w)
	e.mobeiProjectWorld(w, actor)
	return writePrivate(shared, MobeiSignupKey, w)
}
func mobeiHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return "local" + hex.EncodeToString(h[:])
}
func mobeiSorted(u *MobeiUnion) []MobeiPlayer {
	list := []MobeiPlayer{}
	for _, p := range u.Players {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].SlotTid < list[j].SlotTid })
	return list
}
