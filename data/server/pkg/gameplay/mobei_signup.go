package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

const MobeiSignupKey = "mobei:signup"

type MobeiPlayer struct {
	PlayerID  int64 `json:"playerId" msgpack:"playerId"`
	SlotTid   int64 `json:"slotTid" msgpack:"slotTid"`
	TeamPower int64 `json:"teamPower" msgpack:"teamPower"`
	HPCount   int64 `json:"hpCount" msgpack:"hpCount"`
	HPMax     int64 `json:"hpMax" msgpack:"hpMax"`
	CurHP     int64 `json:"curHp" msgpack:"curHp"`
	BuffList  []any `json:"buffList" msgpack:"buffList"`
}
type MobeiGroup struct {
	GroupType int64 `json:"groupType" msgpack:"groupType"`
	GroupID   int64 `json:"groupId" msgpack:"groupId"`
}
type MobeiEnemy struct {
	UnionID   int64  `json:"unionId" msgpack:"unionId"`
	Name      string `json:"name" msgpack:"name"`
	MemberNum int64  `json:"memberNum" msgpack:"memberNum"`
	ServerID  int64  `json:"serverId" msgpack:"serverId"`
	Flag      int64  `json:"flag" msgpack:"flag"`
}
type MobeiBase struct {
	GroupInfo  *MobeiGroup `json:"groupInfo" msgpack:"groupInfo"`
	Cross      bool        `json:"cross" msgpack:"cross"`
	UnionID    int64       `json:"unionId" msgpack:"unionId"`
	MaxType    int64       `json:"maxType" msgpack:"maxType"`
	EnemyUnion *MobeiEnemy `json:"enemyUnion" msgpack:"enemyUnion"`
}
type MobeiMember struct {
	Account string
	Joined  int64
}
type MobeiUnion struct {
	ID, Enemy, Group, Damage int64
	Members                  map[int64]MobeiMember
	Players                  map[int64]MobeiPlayer
}
type MobeiDay struct {
	Combat               *MobeiCombat
	Day, Created, Server int64
	Unions               map[int64]*MobeiUnion
}
type MobeiWorld struct{ Days map[string]*MobeiDay }
type MobeiSnapshot struct {
	Stage              int
	Day, Server, Union int64
	Eligible           bool
	Players            []MobeiPlayer
}

// Discovery only: the adapter recomputes this under the world/union locks. Once
// frozen, unrelated guilds do not enter a preparation viewer's transaction.
func (e *Engine) MobeiRequiredIDs(shared, unions, actor *storage.Role, op string, target int64) ([]int64, error) {
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	world, err := readPrivate[*MobeiWorld](shared, MobeiSignupKey)
	if err != nil {
		return nil, err
	}
	day, stage := e.MobeiCalendar()
	var d *MobeiDay
	if world != nil {
		d = world.Days[fmt.Sprintf("%d:%d", Get(actor, 1061), day)]
		d = mobeiHistoryDay(world, d, actor, op)
	}
	all := d == nil && stage == 1 && op != "getSelfTeam" && op != "poll" && op != "refresh"
	ids := []int64{}
	seen := map[int64]bool{}
	add := func(id int64) {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	add(actor.ID)
	if d != nil && (mobeiCombatOp(op) || stage >= 2) && op != "refresh" {
		own := mobeiFind(d, actor.ID)
		pair := []*MobeiUnion{}
		if own != nil {
			pair = append(pair, own, d.Unions[own.Enemy])
		}
		for _, u := range pair {
			if u != nil {
				for id := range u.Players {
					add(id)
				}
				if g := registry.Guilds[u.ID]; g != nil {
					add(g.Leader)
				}
			}
		}
	}
	if d != nil && mobeiRosterOperation(op) {
		for id, frozen := range d.Unions {
			g := registry.Guilds[id]
			if g == nil || frozen == nil {
				continue
			}
			add(g.Leader)
			if op == "getGroupInfo" || (op == "getMemberList" && id == target) {
				for member := range frozen.Members {
					add(member)
				}
			}
		}
	}
	for _, g := range registry.Guilds {
		if g == nil {
			continue
		}
		_, own := g.Members[actor.ID]
		if all {
			for id := range g.Members {
				add(id)
			}
		}
		if own {
			add(g.Leader)
		}
		if own && d != nil {
			if u := d.Unions[g.ID]; u != nil {
				for id := range u.Players {
					add(id)
				}
				if enemy := registry.Guilds[u.Enemy]; enemy != nil {
					add(enemy.Leader)
				}
			}
		}
	}
	return ids, nil
}

func (e *Engine) MobeiCalendar() (int64, int) {
	day := (e.Sec() + 28800) / 86400
	wd := (day+3)%7 + 1
	open := false
	for _, v := range e.Config.Constants.A("MO_BEI_OPEN_DAY") {
		if fmt.Sprint(v) == fmt.Sprint(wd) {
			open = true
		}
	}
	if !open {
		return day, 0
	}
	sec := (e.Sec() + 28800) % 86400
	if sec < e.Config.Constants.N("MO_BEI_READY_TIME") {
		return day, 1
	}
	if sec < e.Config.Constants.N("MO_BEI_FIGHT_TIME") {
		return day, 2
	}
	return day, 3
}
func mobeiMember(g *UnionData, id, day, server int64, roles map[string]*storage.Role) (*storage.Role, bool) {
	if g == nil {
		return nil, false
	}
	m, ok := g.Members[id]
	r := roles[m.Account]
	return r, ok && m.ID == id && r != nil && r.ID == id && r.Account == m.Account && Get(r, 1052) == g.ID && Get(r, 1061) == server && m.Joined > 0 && m.Joined < day*86400-28800 && Get(r, Key(2004, 5035)) != 0
}
func mobeiGuild(g *UnionData, server int64, roles map[string]*storage.Role) bool {
	if g == nil {
		return false
	}
	m, ok := g.Members[g.Leader]
	r := roles[m.Account]
	return ok && r != nil && r.ID == g.Leader && r.Account == m.Account && Get(r, 1052) == g.ID && Get(r, 1061) == server
}

// Local rule: freeze the first preparation query's real, positive weekly-damage
// guilds into adjacent pairs in tier 1. No byes, bots or rewards are produced.
func (e *Engine) MobeiSignup(shared, unions, actor *storage.Role, roles map[string]*storage.Role, op string, slot int64) (any, MobeiSnapshot, error) {
	day, stage := e.MobeiCalendar()
	server := Get(actor, 1061)
	if actor.ID <= 0 || actor.Account == "" || server <= 0 || roles[actor.Account] != actor {
		return nil, MobeiSnapshot{}, Deny("invalid mobei actor identity")
	}
	snap := MobeiSnapshot{Day: day, Server: server, Stage: stage, Players: []MobeiPlayer{}}
	if Get(actor, Key(2004, 5035)) == 0 {
		return nil, snap, Deny("mobei locked")
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, snap, err
	}
	var guild *UnionData
	for _, g := range registry.Guilds {
		if g != nil {
			if _, ok := g.Members[actor.ID]; ok {
				if guild != nil {
					return nil, snap, Deny("duplicate mobei union membership")
				}
				guild = g
			}
		}
	}
	if guild != nil {
		m := guild.Members[actor.ID]
		if m.Account != actor.Account || Get(actor, 1052) != guild.ID {
			return nil, snap, Deny("mobei membership mismatch")
		}
		snap.Union = guild.ID
	}
	world, err := readPrivate[*MobeiWorld](shared, MobeiSignupKey)
	if err != nil {
		return nil, snap, err
	}
	if world == nil {
		world = &MobeiWorld{Days: map[string]*MobeiDay{}}
	}
	if world.Days == nil {
		world.Days = map[string]*MobeiDay{}
	}
	key := fmt.Sprintf("%d:%d", server, day)
	d := world.Days[key]
	e.mobeiFinalize(world)
	e.mobeiProjectWorld(world, actor)
	if op == "refresh" {
		if er := writePrivate(shared, MobeiSignupKey, world); er != nil {
			return nil, snap, er
		}
		return map[string]any{}, snap, nil
	}
	if d == nil && stage == 1 && op != "getSelfTeam" && op != "poll" {
		d = &MobeiDay{Day: day, Server: server, Created: e.Sec(), Unions: map[int64]*MobeiUnion{}}
		candidates := []*UnionData{}
		for _, g := range registry.Guilds {
			if g == nil {
				continue
			}
			if g.BossWeek != (day+3)/7 || g.BossWeekDamage <= 0 || !mobeiGuild(g, server, roles) {
				continue
			}
			valid := false
			for id := range g.Members {
				if _, ok := mobeiMember(g, id, day, server, roles); ok {
					valid = true
					break
				}
			}
			if valid {
				candidates = append(candidates, g)
			}
		}
		sort.Slice(candidates, func(i, j int) bool {
			a, b := candidates[i], candidates[j]
			if a.BossWeekDamage == b.BossWeekDamage {
				return a.ID < b.ID
			}
			return a.BossWeekDamage > b.BossWeekDamage
		})
		for i := 0; i+1 < len(candidates); i += 2 {
			for j := 0; j < 2; j++ {
				g := candidates[i+j]
				u := &MobeiUnion{ID: g.ID, Enemy: candidates[i+1-j].ID, Group: int64(i/2 + 1), Damage: g.BossWeekDamage, Members: map[int64]MobeiMember{}, Players: map[int64]MobeiPlayer{}}
				for id, m := range g.Members {
					if _, ok := mobeiMember(g, id, day, server, roles); ok {
						u.Members[id] = MobeiMember{m.Account, m.Joined}
					}
				}
				d.Unions[g.ID] = u
			}
		}
		world.Days[key] = d
	}
	if mobeiCombatOp(op) || (stage >= 2 && (op == "enter" || op == "poll" || op == "getSelfTeam" || op == "getBaseData")) {
		d = mobeiHistoryDay(world, d, actor, op)
		out, v, er := e.mobeiCombatQuery(world, d, registry, actor, roles, op, slot, stage)
		if er != nil {
			return nil, v, er
		}
		e.mobeiProjectWorld(world, actor)
		if er = writePrivate(shared, MobeiSignupKey, world); er != nil {
			return nil, v, er
		}
		return out, v, nil
	}
	var own *MobeiUnion
	if d != nil && guild != nil {
		own = d.Unions[guild.ID]
	}
	validMember := func(id int64) bool {
		if own == nil {
			return false
		}
		old, ok := own.Members[id]
		_, valid := mobeiMember(guild, id, day, server, roles)
		return ok && valid && guild.Members[id].Joined == old.Joined && guild.Members[id].Account == old.Account
	}
	if own != nil && mobeiGuild(guild, server, roles) && mobeiGuild(registry.Guilds[own.Enemy], server, roles) && validMember(actor.ID) {
		snap.Eligible = stage == 1
	}
	list := func() {
		snap.Players = []MobeiPlayer{}
		if own != nil {
			for id, row := range own.Players {
				if validMember(id) {
					snap.Players = append(snap.Players, row)
				}
			}
		}
		sort.Slice(snap.Players, func(i, j int) bool { return snap.Players[i].SlotTid < snap.Players[j].SlotTid })
	}
	list()
	var out any
	switch op {
	case "getGroupInfo", "getUnionList", "getMemberList", "unionBossScore":
		out, err = e.mobeiRoster(unions, registry, d, roles, snap.Union, server, day, op, slot)
		if err != nil {
			return nil, snap, err
		}
	case "getBaseData":
		b := MobeiBase{UnionID: snap.Union, MaxType: 1}
		if snap.Eligible {
			enemy := registry.Guilds[own.Enemy]
			b.GroupInfo = &MobeiGroup{1, own.Group}
			b.EnemyUnion = &MobeiEnemy{enemy.ID, enemy.Name, int64(len(enemy.Members)), server, enemy.Flag}
		}
		out = b
	case "getSelfTeam", "poll":
		out = map[string]any{"playerList": snap.Players}
	case "enter", "join", "leave":
		if !snap.Eligible {
			return nil, snap, Deny("mobei preparation qualification unavailable")
		}
		if op == "join" {
			if e.Config.Get("MoBeiSlot", slot) == nil {
				return nil, snap, Deny("invalid mobei slot")
			}
			for id, row := range own.Players {
				if id != actor.ID && row.SlotTid == slot && validMember(id) {
					return nil, snap, Deny("mobei slot occupied")
				}
			}
			hasTeam := false
			if d.Combat != nil {
				_, hasTeam = d.Combat.Teams[actor.ID]
			}
			if old, ok := own.Players[actor.ID]; !ok || old.SlotTid != slot || !hasTeam {
				// Capture actual selected giants, using the existing combat stat builder.
				if er := e.CombatDerived(actor); er != nil {
					return nil, snap, er
				}
				hp, power := int64(0), int64(0)
				seen := map[int64]bool{}
				for pos := int64(1); pos <= 25; pos++ {
					if id := Get(actor, Key(1024, pos)); id > 0 {
						if seen[id] {
							return nil, snap, Deny("duplicate mobei formation giant")
						}
						seen[id] = true
						g, er := e.combatGiant(actor, id, pos)
						if er != nil {
							return nil, snap, er
						}
						p := Get(actor, Key(52099, id))
						const maxSafe = int64(9007199254740991)
						if g.HP <= 0 || p < 0 || g.HP > maxSafe-hp || p > maxSafe-power {
							return nil, snap, Deny("mobei formation stats out of range")
						}
						hp += g.HP
						power += p
					}
				}
				if hp <= 0 {
					return nil, snap, Deny("mobei requires a real formation")
				}
				if er := e.mobeiCapture(d, actor); er != nil {
					return nil, snap, er
				}
				hp = d.Combat.Teams[actor.ID].Team.HP
				own.Players[actor.ID] = MobeiPlayer{actor.ID, slot, power, e.Config.Constants.N("MO_BEI_HP_COUNT"), hp, hp, []any{}}
			}
		} else if op == "leave" {
			delete(own.Players, actor.ID)
		} else {
			actor.Set(2152, e.Sec())
		}
		list()
		if op == "enter" {
			out = map[string]any{"playerList": snap.Players}
		} else {
			out = map[string]any{}
		}
	default:
		return nil, snap, Deny("unsupported mobei preparation operation")
	}
	if world != nil {
		if err = writePrivate(shared, MobeiSignupKey, world); err != nil {
			return nil, snap, err
		}
	}
	return out, snap, nil
}
