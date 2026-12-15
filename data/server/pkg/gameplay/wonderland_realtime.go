package gameplay

import "shiguang/pkg/storage"

// Presence is a projection of committed commands, never a source of rewards.
type WonderlandPresence struct {
	Boss, BossDay           int64
	Floor, Island, Revision int64
	Position                WonderlandPosition
	Entered, Battle         bool
}

type WonderlandRealtimePush struct {
	Boss, Day                                                         int64
	World, Group                                                      string
	Period, Server, Audience, Source, Floor, Island, Revision, Damage int64
	OpCode                                                            int
}

func (p *WonderlandRealtimePush) SharedAccount() string { return p.World }

// Capture must run in the same world/actor transaction as the actual command.
func (e *Engine) WonderlandRealtime(world, actor *storage.Role, op string) (map[string][]*WonderlandRealtimePush, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil || u == nil {
		return nil, err
	}
	b, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil || b == nil || b.Period != u.Period || b.Groups[u.Group] == nil {
		return nil, err
	}
	g := b.Groups[u.Group]
	if g.Presence == nil {
		g.Presence = map[int64]*WonderlandPresence{}
	}
	previous := g.Presence[actor.ID]
	rev := int64(1)
	if previous != nil {
		rev = previous.Revision
	}
	battle, err := readPrivate[*WonderlandBattle](actor, wonderBattleKey)
	if err != nil {
		return nil, err
	}
	entered := battle != nil && battle.Entered && battle.Period == u.Period && battle.Group == u.Group && battle.Island == u.Island && (battle.Floor == wonderFloorID(u) || battle.Floor == 0 && wonderFloorID(u) == 1)
	if previous != nil && (previous.Entered != u.Entered || previous.Battle != entered || previous.Floor != wonderFloorID(u) || previous.Island != u.Island) {
		rev++
	}
	g.Presence[actor.ID] = &WonderlandPresence{Floor: wonderFloorID(u), Island: u.Island, Position: u.Position, Entered: u.Entered, Battle: entered, Revision: rev}
	if battle != nil {
		g.Presence[actor.ID].Boss = battle.Boss
		g.Presence[actor.ID].BossDay = battle.BossDay
		if previous != nil && (previous.Boss != battle.Boss || previous.BossDay != battle.BossDay) {
			g.Presence[actor.ID].Revision++
			rev++
		}
	}
	if err = writePrivate(world, wonderWorldKey, b); err != nil {
		return nil, err
	}
	out := map[string][]*WonderlandRealtimePush{}
	if op == "bossReward" {
		out[actor.Account] = []*WonderlandRealtimePush{{World: world.Account, Group: u.Group, Period: u.Period, Server: Get(actor, 1061), Audience: actor.ID, Source: actor.ID, OpCode: 28929}}
		return out, nil
	}
	// The roster validator also rejects stale union membership and activity periods.
	if !u.Entered {
		return out, nil
	}
	accounts, err := e.WonderlandRosterAccounts(world, actor)
	if IsRefusal(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for account, id := range accounts {
		makePush := func(code int) *WonderlandRealtimePush {
			return &WonderlandRealtimePush{World: world.Account, Group: u.Group, Period: u.Period, Server: Get(actor, 1061), Audience: id, Source: actor.ID, Floor: wonderFloorID(u), Island: u.Island, Revision: rev, OpCode: code}
		}
		if op == "enterActivity" || op == "getUserData" || op == "enterFloor" || op == "floorBoxReceive" || op == "helpLogReceive" || op == "helpLogReceiveAll" || op == "bossReward" || op == "battleFieldOperate" {
			out[account] = append(out[account], makePush(28929))
		}
		if boss := g.BossDays[e.wonderBossDay()]; boss != nil && (op == "enterActivity" || op == "getUserData" || (battle != nil && battle.Boss > 0 && op != "battleFieldLeave")) {
			codes := []int{28886}
			if op == "battleFieldOperate" {
				codes = []int{28885, 28886}
				if boss.DeadAt == e.Sec() {
					codes = append(codes, 28887)
				}
			}
			for _, code := range codes {
				p := makePush(code)
				p.Boss = boss.Monster
				p.Day = boss.Day
				p.Damage = boss.Damage
				out[account] = append(out[account], p)
			}
		}
		if id != actor.ID && (op == "move" || op == "enterActivity" || op == "enterFloor") {
			out[account] = append(out[account], makePush(28870))
		}
		if op == "battleFieldEnter" && (battle == nil || battle.Boss == 0) && (previous == nil || !previous.Battle) {
			out[account] = append(out[account], makePush(28883))
		}
		if op == "battleFieldLeave" && previous != nil && previous.Battle && previous.Boss == 0 {
			out[account] = append(out[account], makePush(28884))
		}
		if op == "battleFieldOperate" && (battle == nil || battle.Boss == 0) {
			guard := wonderGuardians(g, wonderFloorID(u))[u.Island]
			if guard != nil {
				p := makePush(28885)
				p.Damage = guard.Damage
				out[account] = append(out[account], p)
			}
		}
	}
	return out, nil
}

func (p *WonderlandRealtimePush) RefreshForRole(e *Engine, world, actor *storage.Role) (int, any, error) {
	if actor.ID != p.Audience || Get(actor, 1061) != p.Server {
		return 0, nil, nil
	}
	if p.OpCode == 28929 {
		_, end, _ := e.activityPeriod()
		if e.Sec() >= end {
			g, _, err := e.wonderBossForDay(world, actor, e.wonderBossDay())
			if IsRefusal(err) {
				return 0, nil, nil
			}
			if err != nil {
				return 0, nil, err
			}
			u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
			if err != nil {
				return 0, nil, err
			}
			if u == nil || u.Group != p.Group || u.Period != p.Period {
				return 0, nil, nil
			}
			return 28929, wonderlandRewardDots(g, u, actor), nil
		}
	}
	if p.OpCode == 28888 {
		g, _, err := e.wonderBossForDay(world, actor, p.Day)
		if IsRefusal(err) {
			return 0, nil, nil
		}
		if err != nil {
			return 0, nil, err
		}
		return p.refreshBoss(e, world, actor, g)
	}
	accounts, err := e.WonderlandRosterAccounts(world, actor)
	if IsRefusal(err) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return 0, nil, err
	}
	if u == nil || u.Period != p.Period || u.Group != p.Group {
		return 0, nil, nil
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return 0, nil, err
	}
	if book == nil || book.Period != p.Period {
		return 0, nil, nil
	}
	g := book.Groups[p.Group]
	if g == nil || g.Server != p.Server {
		return 0, nil, nil
	}
	actual, err := ReadUnions(world)
	if err != nil {
		return 0, nil, err
	}
	guild := actual.ForRole(actor.ID)
	if g.Union > 0 && (guild == nil || guild.ID != g.Union || guild.Members[actor.ID].Account != actor.Account) || g.Union == 0 && guild != nil {
		return 0, nil, nil
	}
	if p.Boss > 0 {
		return p.refreshBoss(e, world, actor, g)
	}
	if p.OpCode == 28929 {
		return 28929, wonderlandRewardDots(g, u, actor), nil
	}
	if accounts[g.Members[p.Source]] != p.Source || wonderFloorID(u) != p.Floor {
		return 0, nil, nil
	}
	source := g.Presence[p.Source]
	if source == nil || !source.Entered || source.Floor != p.Floor || source.Island != p.Island {
		return 0, nil, nil
	}
	if p.OpCode == 28870 {
		return 28870, map[string]any{"userData": map[string]any{"userId": p.Source, "isLand": source.Island, "position": source.Position, "floorId": source.Floor}}, nil
	}
	battle, err := readPrivate[*WonderlandBattle](actor, wonderBattleKey)
	if err != nil {
		return 0, nil, err
	}
	if battle == nil || !battle.Entered || battle.Period != p.Period || battle.Group != p.Group || battle.Island != p.Island || u.Island != p.Island || (battle.Floor != p.Floor && !(battle.Floor == 0 && p.Floor == 1)) {
		return 0, nil, nil
	}
	guard := wonderGuardians(g, p.Floor)[p.Island]
	if guard == nil {
		return 0, nil, nil
	}
	if p.OpCode == 28885 {
		if guard.Damage != p.Damage {
			return 0, nil, nil
		}
		return 28885, map[string]any{"attackResult": []any{map[string]any{"monsterId": guard.Monster, "allBlood": guard.HP, "reBlood": guard.Damage, "attackUserId": p.Source, "attackUserUnionId": g.Union, "attackTime": guard.LastAttack * 1000}}}, nil
	}
	if source.Revision != p.Revision || (p.OpCode == 28883) != source.Battle {
		return 0, nil, nil
	}
	return p.OpCode, map[string]any{"userId": p.Source, "monsterId": guard.Monster, "islandId": p.Island, "floorId": p.Floor}, nil
}

func wonderlandRewardDots(g *WonderlandGroup, u *WonderlandUser, actor *storage.Role) any {
	box, help := false, false
	for _, b := range g.FloorBoxes {
		if b != nil && b.Eligible[actor.ID] == actor.Account && b.Received[actor.ID] == nil {
			box = true
		}
	}
	for _, guard := range wonderGuardians(g, wonderFloorID(u)) {
		if guard != nil && guard.FinderReward != nil {
			r := guard.FinderReward
			if !r.Claimed && r.Player == actor.ID && r.Account == actor.Account && r.Server == Get(actor, 1061) {
				help = true
			}
		}
	}
	days := []int64{}
	for day, boss := range g.BossDays {
		if boss != nil && boss.DeadAt > 0 && boss.Eligible[actor.ID] == actor.Account && boss.Contributions[actor.ID] > 0 && !boss.Claimed[actor.ID] {
			days = append(days, day)
		}
	}
	return map[string]any{"boxReward": box, "helpReward": help, "bossRewardDays": days}
}
