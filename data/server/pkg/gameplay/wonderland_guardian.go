package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type WonderlandGuardian struct {
	FinderReward                                                     *WonderlandFinderReward
	Contributions                                                    map[int64]*WonderlandContribution
	Position                                                         WonderlandPosition
	Island, Monster, Finder, Created, HP, Damage, LastAttack, Killer int64
}
type WonderlandBattle struct {
	Boss, BossDay         int64
	Period, Island, Floor int64
	Group                 string
	Entered               bool
}

const wonderBattleKey = "wonderland:battle:v1"

func WonderlandGuardianRecipients(world, actor *storage.Role) (map[string]int64, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	if u == nil || book == nil || book.Period != u.Period || book.Groups[u.Group] == nil {
		return nil, Deny("wonderland group unavailable")
	}
	g := book.Groups[u.Group]
	unions, err := readWonderlandUnions(world, u.Period)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{actor.Account: actor.ID}
	for _, guild := range unions.Guilds {
		if guild == nil || guild.ID != g.Union {
			continue
		}
		for id, account := range g.Members {
			memberFloor := g.MemberFloors[id]
			if memberFloor == 0 {
				memberFloor = 1
			}
			if memberFloor != wonderFloorID(u) {
				continue
			}
			if m, ok := guild.Members[id]; ok && m.Account == account {
				out[account] = id
			}
		}
	}
	return out, nil
}

func (g *WonderlandGuardian) monster() any {
	hits := []any{}
	if len(g.Contributions) > 0 {
		ids := []int64{}
		for id := range g.Contributions {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			c := g.Contributions[id]
			hits = append(hits, map[string]any{"userId": id, "reBlood": c.Damage, "time": c.Time * 1000})
		}
	} else if g.Damage > 0 {
		hits = append(hits, map[string]any{"userId": g.Finder, "reBlood": g.Damage, "time": g.LastAttack * 1000})
	}
	return map[string]any{"monsterId": g.Monster, "allBlood": g.HP, "reBlood": g.Damage, "reBloodData": hits, "findUserId": g.Finder, "beginTime": g.Created * 1000, "createTime": g.Created * 1000, "killerUserId": g.Killer}
}
func (g *WonderlandGuardian) event() any {
	finished := int64(0)
	if g.Damage >= g.HP {
		finished = 1
	}
	return map[string]any{"eventId": int64(9), "eventUnId": g.Created*100000 + g.Island, "userId": g.Finder, "findUser": g.Finder, "isLandId": g.Island, "position": []WonderlandPosition{g.Position}, "finishFlag": finished, "monster": g.monster()}
}

func (e *Engine) WonderlandGuardian(world, actor *storage.Role, op string, activity, kind, island, target int64, pos WonderlandPosition, support ...WonderlandSupport) (any, any, error) {
	deny := func(s string) (any, any, error) { return nil, nil, Deny(s) }
	if activity != 819 {
		return deny("invalid wonderland activity")
	}
	b, err := readPrivate[*WonderlandBattle](actor, wonderBattleKey)
	if err != nil {
		return nil, nil, err
	}
	if op != "battleFieldLeave" && (op == "battleFieldEnter" && kind == 2 || op != "battleFieldEnter" && b != nil && b.Boss > 0) {
		return e.wonderBossCommand(world, actor, op, kind, target, b)
	}
	if op == "battleFieldLeave" {
		if b == nil || !b.Entered {
			return deny("wonderland battlefield not entered")
		}
		b.Entered = false
		return map[string]any{"left": true}, nil, writePrivate(actor, wonderBattleKey, b)
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period {
		return deny("wonderland not entered")
	}
	out, err := e.WonderlandFoundation(world, actor, "getUserData", activity)
	if err != nil {
		return nil, nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, nil, err
	}
	g := book.Groups[u.Group]
	floor := wonderFloorState(g, wonderFloorID(u))
	if floor == nil {
		return deny("wonderland player floor unavailable")
	}
	if op == "battleFieldEnter" {
		if kind != 1 || target != 0 || island != u.Island {
			return deny("invalid wonderland battlefield")
		}
		b = &WonderlandBattle{Period: period, Floor: floor.ID, Island: island, Group: u.Group, Entered: true}
	}
	if b == nil || !b.Entered || b.Period != period || b.Group != u.Group || b.Island != u.Island || (b.Floor != 0 && b.Floor != floor.ID) || b.Floor == 0 && floor.ID != 1 {
		return deny("wonderland battlefield not entered")
	}
	guardian := wonderGuardians(g, floor.ID)[b.Island]
	if guardian == nil {
		return deny("wonderland guardian unavailable")
	}
	if op == "battleFieldEnter" {
		if guardian.Position != pos || guardian.Damage >= guardian.HP {
			return deny("wonderland guardian unavailable")
		}
		dx, dy := pos.X-u.Position.X, pos.Y-u.Position.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx+dy != 1 {
			return deny("wonderland guardian out of reach")
		}
		if err = writePrivate(actor, wonderBattleKey, b); err != nil {
			return nil, nil, err
		}
		return map[string]any{"battleField": map[string]any{"monsterData": guardian.monster(), "userData": out.(map[string]any)["userData"]}}, nil, nil
	}
	if op == "battleFieldData" {
		return map[string]any{"monsterData": guardian.monster()}, nil, nil
	}
	if op != "battleFieldOperate" || kind != 1 || target != guardian.Monster {
		return deny("invalid wonderland battle operation")
	}
	if guardian.HP <= 0 || guardian.Damage < 0 || guardian.Damage >= guardian.HP || e.Sec() <= guardian.LastAttack {
		return deny("wonderland guardian attack unavailable")
	}
	data := out.(map[string]any)["userData"].(map[string]any)
	damage, err := e.wonderApplyAssistedAttack(world, actor, guardian, support)
	if err != nil {
		return nil, nil, err
	}
	quota, err := e.WonderlandAssistCounts(actor)
	if err != nil {
		return nil, nil, err
	}
	data["helpNum"] = 1 - quota.Helped
	guardian.LastAttack = e.Sec()
	award := NewAward()
	key := int64(0)
	var current *WonderlandIsland
	for i := range floor.Islands {
		if floor.Islands[i].ID == b.Island {
			current = &floor.Islands[i]
		}
	}
	if current == nil {
		return deny("wonderland island unavailable")
	}
	if guardian.Damage == guardian.HP {
		if current.Keys != 0 {
			return deny("wonderland guardian already rewarded")
		}
		current.Keys = 1
		key = 1
		guardian.Killer = actor.ID
		// New deaths only: local finder reward is separate from the existing killer reward.
		if g.Server > 0 && g.Server == Get(actor, 1061) && g.Members[guardian.Finder] != "" {
			guardian.FinderReward = &WonderlandFinderReward{Version: 1, Player: guardian.Finder, Account: g.Members[guardian.Finder], Server: g.Server, Amount: 1, Created: e.Sec()}
		}
		if err = e.Grant(actor, award, 101000, 1); err != nil {
			return nil, nil, err
		}
	}
	var cells []WonderlandLattice
	for i := range current.Lattice {
		if current.Lattice[i].Position == guardian.Position {
			c := &current.Lattice[i]
			c.Event = guardian.event()
			if key > 0 {
				c.Finish = 1
			}
			cells = []WonderlandLattice{*c}
		}
	}
	if len(cells) != 1 {
		return deny("wonderland guardian lattice missing")
	}
	if key > 0 {
		if err = e.wonderUnlockNextFloor(g, floor); err != nil {
			return nil, nil, err
		}
		data["unionData"].(map[string]any)["maxFloorId"] = wonderMaxFloor(g)
	}
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, nil, err
	}
	maxProgress, err := e.wonderMaxFloorProgress(g)
	if err != nil {
		return nil, nil, err
	}
	data["unionData"].(map[string]any)["maxFloorExploreProgress"] = maxProgress
	push := map[string]any{"floorId": floor.ID, "islandId": b.Island, "keyNum": current.Keys, "exploreProgress": current.Progress, "lattices": cells, "opSelf": true}
	return map[string]any{"userData": data, "monsterData": guardian.monster(), "eventData": guardian.event(), "battleResult": map[string]any{"damage": damage}, "rewardData": map[string]any{"reward": award, "score": int64(0), "keyNum": key}}, push, nil
}
