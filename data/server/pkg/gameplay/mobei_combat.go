package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) mobeiFinalize(w *MobeiWorld) {
	for _, d := range w.Days {
		if d.Combat == nil || e.Sec() < d.Day*86400-28800+e.Config.Constants.N("MO_BEI_FIGHT_TIME") {
			continue
		}
		c := d.Combat
		for id, a := range c.Actors {
			if a.Fights == 0 || a.Settlement != nil {
				continue
			}
			u := mobeiFind(d, id)
			if u == nil || d.Unions[u.Enemy] == nil {
				continue
			}
			mine, enemy := mobeiScore(d, u), mobeiScore(d, d.Unions[u.Enemy])
			n := c.Rules.LoseUnion
			if mine > enemy {
				n = c.Rules.WinUnion
			}
			award := NewAward()
			award.IDs = append(award.IDs, c.Rules.Item)
			award.Counts = append(award.Counts, n)
			a.Settlement = &MobeiSettlement{mine, enemy, mine > enemy, award}
		}
	}
}
func (e *Engine) mobeiCombatQuery(w *MobeiWorld, d *MobeiDay, registry *UnionRegistry, actor *storage.Role, roles map[string]*storage.Role, op string, target int64, stage int) (any, MobeiSnapshot, error) {
	day, _ := e.MobeiCalendar()
	server := Get(actor, 1061)
	snap := MobeiSnapshot{Day: day, Server: server, Stage: stage, Players: []MobeiPlayer{}}
	e.mobeiFinalize(w)
	base := MobeiBase{UnionID: Get(actor, 1052), MaxType: 1}
	if op == "getAwardConfigs" {
		rules := e.mobeiRules()
		if d != nil && d.Combat != nil {
			rules = d.Combat.Rules
		}
		return e.mobeiConfig(rules), snap, nil
	}
	if op == "settleAward" {
		days := []*MobeiDay{}
		for _, v := range w.Days {
			if v.Server == server && v.Combat != nil {
				if a := v.Combat.Actors[actor.ID]; a != nil && a.Settlement != nil && !a.Claimed {
					u := mobeiFind(v, actor.ID)
					if u != nil && u.Members[actor.ID].Account == actor.Account {
						days = append(days, v)
					}
				}
			}
		}
		sort.Slice(days, func(i, j int) bool { return days[i].Day < days[j].Day })
		if len(days) == 0 {
			return nil, snap, Deny("mobei settlement unavailable or already claimed")
		}
		v := days[0]
		a := v.Combat.Actors[actor.ID]
		award := NewAward()
		for i, id := range a.Settlement.Award.IDs {
			if err := e.Grant(actor, award, id, a.Settlement.Award.Counts[i]); err != nil {
				return nil, snap, err
			}
		}
		a.Claimed = true
		state(actor)["mobei:history-day"] = v.Day
		actor.Set(3152, e.Sec())
		actor.Set(8152, len(days) > 1)
		out := *a.Settlement
		out.Award = award
		return out, snap, nil
	}
	if d == nil || d.Combat == nil {
		if op == "getBaseData" {
			return base, snap, nil
		}
		return nil, snap, Deny("mobei combat snapshot unavailable")
	}
	c := d.Combat
	u := mobeiFind(d, actor.ID)
	if u == nil {
		if op == "getBaseData" {
			return base, snap, nil
		}
		return nil, snap, Deny("mobei participant unavailable")
	}
	enemy := d.Unions[u.Enemy]
	if enemy == nil || !mobeiValid(u, registry.Guilds[u.ID], actor, roles, d.Day, server) || !mobeiGuild(registry.Guilds[u.ID], server, roles) || !mobeiGuild(registry.Guilds[enemy.ID], server, roles) {
		if op == "getBaseData" {
			return base, snap, nil
		}
		return nil, snap, Deny("mobei combat qualification changed")
	}
	snap.Union = u.ID
	snap.Eligible = stage == 2
	a := mobeiActor(c, actor.ID)
	view := func() {
		snap.Players = []MobeiPlayer{}
		for _, p := range mobeiSorted(enemy) {
			if !mobeiValid(enemy, registry.Guilds[enemy.ID], roles[enemy.Members[p.PlayerID].Account], roles, d.Day, server) {
				p.PlayerID = 0
				p.HPCount = 0
				p.CurHP = 0
			}
			if !a.Revealed[p.PlayerID] {
				p.PlayerID = 0
			}
			snap.Players = append(snap.Players, p)
		}
	}
	defer func() { e.mobeiProject(d, actor, u) }()
	if op == "rank500" || op == "rank501" {
		group := u
		if op == "rank501" {
			group = enemy
		}
		result := &RankResult{List: []RankRow{}}
		for id := range group.Players {
			if x := c.Actors[id]; x != nil && x.Score > 0 {
				result.List = append(result.List, RankRow{ID: id, Score: x.Score})
			}
		}
		sort.Slice(result.List, func(i, j int) bool {
			if result.List[i].Score == result.List[j].Score {
				return result.List[i].ID < result.List[j].ID
			}
			return result.List[i].Score > result.List[j].Score
		})
		for i := range result.List {
			result.List[i].Rank = int64(i + 1)
			if result.List[i].ID == actor.ID {
				result.MyRank = int64(i + 1)
				result.MyValue = result.List[i].Score
			}
		}
		if int64(len(result.List)) > target {
			result.List = result.List[:target]
		}
		view()
		return result, snap, nil
	}
	if op == "getFightResultList" {
		if _, ok := u.Players[target]; !ok {
			return nil, snap, Deny("mobei histories outside own team")
		}
		list := []any{}
		if x := c.Actors[target]; x != nil {
			for _, r := range x.Reports {
				list = append(list, map[string]any{"reportId": r.ID, "win": r.Result.Win, "playerId": r.Target})
			}
		}
		view()
		return map[string]any{"resultList": list}, snap, nil
	}
	if op == "getBaseData" {
		g := registry.Guilds[enemy.ID]
		return MobeiBase{GroupInfo: &MobeiGroup{1, u.Group}, UnionID: u.ID, MaxType: 1, EnemyUnion: &MobeiEnemy{g.ID, g.Name, int64(len(g.Members)), server, g.Flag}}, snap, nil
	}
	if op == "getSelfTeam" {
		return map[string]any{"playerList": mobeiSorted(u)}, snap, nil
	}
	if op == "enter" || op == "poll" {
		if stage != 2 {
			return nil, snap, Deny("mobei battle is closed")
		}
		if op == "enter" {
			state(actor)["mobei:history-day"] = d.Day
		}
		view()
		if op == "enter" {
			g := registry.Guilds[enemy.ID]
			return map[string]any{"playerList": snap.Players, "enemyUnion": &MobeiEnemy{g.ID, g.Name, int64(len(g.Members)), server, g.Flag}}, snap, nil
		}
		return map[string]any{"playerList": snap.Players}, snap, nil
	}
	if op == "useItem" || op == "report" {
		if stage != 2 {
			return nil, snap, Deny("mobei item/report battle closed")
		}
		var out any
		var err error
		if op == "useItem" {
			out, err = e.mobeiUseItem(d, registry, actor, roles, u, enemy, target)
		} else {
			out, err = e.mobeiReport(d, registry, actor, roles, u, enemy, target)
		}
		if err != nil {
			return nil, snap, err
		}
		view()
		return out, snap, nil
	}
	if op != "fight" && op != "fightConfirm" {
		return nil, snap, Deny("unsupported mobei combat")
	}
	// Cancel acknowledges a direct receipt but never undoes committed damage.
	if op == "fightConfirm" && target == 1 {
		a.Pending = nil
		if a.Last != nil && a.Last.Direct {
			a.Last.Direct = false
		}
		view()
		return map[string]any{}, snap, nil
	}
	if op == "fightConfirm" && target == 2 && a.Pending == nil && a.Last != nil {
		view()
		return map[string]any{"award": mobeiPreviewAward(c.Rules.Item, a.Last.Reward), "playerInfo": a.Last.Player}, snap, nil
	}
	if stage != 2 {
		return nil, snap, Deny("mobei battle is closed")
	}
	ownTeam, ok := c.Teams[actor.ID]
	if !ok {
		return nil, snap, Deny("mobei real attacking lineup unavailable")
	}
	if _, ok = u.Players[actor.ID]; !ok {
		return nil, snap, Deny("mobei signup required")
	}
	if op == "fight" && a.Last != nil && a.Last.Direct {
		if a.Last.Slot != target {
			return nil, snap, Deny("acknowledge previous mobei direct result first")
		}
		view()
		return mobeiFightReply(a.Last, c.Rules.Item), snap, nil
	}
	if a.Fights >= c.Rules.Fights {
		return nil, snap, Deny("mobei pursuit limit")
	}
	var pending *MobeiPending
	if op == "fight" {
		var p MobeiPlayer
		found := false
		for _, v := range enemy.Players {
			if v.SlotTid == target {
				p = v
				found = true
				break
			}
		}
		if !found || p.HPCount <= 0 || p.CurHP <= 0 {
			return nil, snap, Deny("mobei target exhausted")
		}
		tr := roles[enemy.Members[p.PlayerID].Account]
		if !mobeiValid(enemy, registry.Guilds[enemy.ID], tr, roles, day, server) {
			return nil, snap, Deny("mobei opponent qualification changed")
		}
		def, ok := c.Teams[p.PlayerID]
		if !ok {
			return nil, snap, Deny("mobei real defending lineup unavailable")
		}
		buff := Get(actor, Key(5152, 141103))
		if buff < 0 || buff > c.Rules.Fights-a.Fights {
			return nil, snap, Deny("invalid mobei pursuit buff")
		}
		if a.Pending != nil && a.Pending.Target == p.PlayerID && a.Pending.Version == c.Versions[p.PlayerID] && a.Pending.ActorVersion == c.Versions[actor.ID] && a.Pending.BuffCount == buff {
			view()
			return mobeiFightReply(a.Pending, c.Rules.Item), snap, nil
		}
		attack, defend := mobeiRestore(ownTeam), mobeiRestore(def)
		defend.HP = p.CurHP
		defend.MaxHP = p.HPMax
		debuff := mobeiDebuff(p)
		if debuff < 0 || debuff > e.Config.Constants.N("MO_BEI_DE_BUFF_MAX_COUNT") {
			return nil, snap, Deny("invalid mobei defense buff")
		}
		defRatio := 1000 + debuff*e.Config.Constants.N("MO_BEI_EFFECT_VALUE1")
		if defRatio < 1 {
			return nil, snap, Deny("invalid mobei defense ratio")
		}
		var er error
		defend, er = mobeiScaleTeam(defend, defRatio)
		if er != nil {
			return nil, snap, er
		}
		attackRatio := int64(1000)
		if buff > 0 {
			attackRatio += e.Config.Constants.N("MO_BEI_EFFECT_VALUE2")
		}
		attack, er = mobeiScaleTeam(attack, attackRatio)
		if er != nil {
			return nil, snap, er
		}
		c.Sequence++
		result, err := battle.RunPersistentHP(e.Config, attack, defend, actor.ID^p.PlayerID^c.Sequence)
		if err != nil {
			return nil, snap, err
		}
		points := int64(0)
		reward := c.Rules.LosePersonal
		if result.Win {
			points = 1
			if e.Config.Get("MoBeiSlot", p.SlotTid).N("index") == 1 {
				points = 2
			}
			reward = c.Rules.WinPersonal
		}
		pending = &MobeiPending{Actor: actor.ID, Target: p.PlayerID, Slot: p.SlotTid, Version: c.Versions[p.PlayerID], ActorVersion: c.Versions[actor.ID], BuffCount: buff, Points: points, Reward: reward, Result: MobeiOutcome{result, result.RemainingHP[0], min(p.HPMax, (result.RemainingHP[1]*1000+defRatio-1)/defRatio)}, Player: p}
		pending.ID = mobeiHash([]any{d.Day, d.Server, c.Sequence, actor.ID, pending})
		pending.Result.ReportID = pending.ID
		a.Revealed[p.PlayerID] = true
		if a.Tries < c.Rules.Attempts {
			a.Tries++
			a.Pending = pending
			view()
			return mobeiFightReply(pending, c.Rules.Item), snap, nil
		}
		pending.Direct = true
	} else {
		pending = a.Pending
		if pending == nil {
			return nil, snap, Deny("mobei preview missing")
		}
	}
	p, ok := enemy.Players[pending.Target]
	tr := roles[enemy.Members[pending.Target].Account]
	if !ok || pending.ActorVersion != c.Versions[actor.ID] || pending.BuffCount != Get(actor, Key(5152, 141103)) || pending.Version != c.Versions[pending.Target] || p.CurHP <= 0 || p.HPCount <= 0 || !mobeiValid(enemy, registry.Guilds[enemy.ID], tr, roles, day, server) {
		return nil, snap, Deny("mobei preview stale")
	}
	award := NewAward()
	if pending.Reward > 0 {
		if err := e.Grant(actor, award, c.Rules.Item, pending.Reward); err != nil {
			return nil, snap, err
		}
	}
	if pending.Result.TargetHP <= 0 {
		p.HPCount--
		p.CurHP = 0
		if p.HPCount > 0 {
			p.CurHP = p.HPMax
		}
	} else {
		p.CurHP = min(p.CurHP, pending.Result.TargetHP)
	}
	enemy.Players[p.PlayerID] = p
	c.Versions[p.PlayerID]++
	if pending.BuffCount > 0 {
		actor.Set(Key(5152, 141103), pending.BuffCount-1)
		c.Versions[actor.ID]++
	}
	a.Fights++
	a.Score += pending.Points
	pending.Committed = true
	pending.Player = p
	a.Last = pending
	a.Pending = nil
	a.Reports = append(a.Reports, *pending)
	view()
	if op == "fight" {
		return mobeiFightReply(pending, c.Rules.Item), snap, nil
	}
	return map[string]any{"award": award, "playerInfo": p}, snap, nil
}
func mobeiPreviewAward(item, n int64) *Award {
	a := NewAward()
	if n > 0 {
		a.IDs = append(a.IDs, item)
		a.Counts = append(a.Counts, n)
	}
	return a
}
func mobeiFightReply(p *MobeiPending, item int64) any {
	return map[string]any{"result": p.Result, "award": mobeiPreviewAward(item, p.Reward), "lionCount": p.Points, "playerInfo": p.Player}
}
func (e *Engine) MobeiReplay(shared, unions, actor *storage.Role, id string) (any, error) {
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	w, err := readPrivate[*MobeiWorld](shared, MobeiSignupKey)
	if err != nil {
		return nil, err
	}
	if w != nil {
		for _, d := range w.Days {
			if d.Server != Get(actor, 1061) || d.Combat == nil {
				continue
			}
			u := mobeiFind(d, actor.ID)
			if u == nil || u.Members[actor.ID].Account != actor.Account || Get(actor, 1052) != u.ID {
				continue
			}
			if !mobeiValid(u, registry.Guilds[u.ID], actor, map[string]*storage.Role{actor.Account: actor}, d.Day, d.Server) {
				continue
			}
			for player := range u.Players {
				if a := d.Combat.Actors[player]; a != nil {
					for _, r := range a.Reports {
						if r.ID == id {
							return map[string]any{"fightResult": r.Result}, nil
						}
					}
				}
			}
		}
	}
	return nil, Deny("mobei replay missing or forbidden")
}
