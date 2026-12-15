package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Yield is stored in sixtieths of an item, preserving partial minutes across
// requests and ownership transitions. No income precedes actual battlefield entry.
type YanFireYield struct{ Fame, Arm int64 }
type YanFireEconomyPlayer struct {
	Cities            map[int64]*YanFireYield
	TaskDay           int64
	Finished, Claimed map[int64]bool
}
type YanFireEconomy struct {
	Through int64
	Players map[int64]*YanFireEconomyPlayer
}

func yanFireEconomy(b *YanFireBattle) *YanFireEconomy {
	if b.Economy == nil {
		through := b.Period + 34*3600
		if b.Combat != nil {
			through = max(through, b.Combat.Through)
		}
		b.Economy = &YanFireEconomy{Through: through, Players: map[int64]*YanFireEconomyPlayer{}}
	}
	return b.Economy
}
func yanFireEconomyPlayer(b *YanFireBattle, id, day int64) *YanFireEconomyPlayer {
	w := yanFireEconomy(b)
	p := w.Players[id]
	if p == nil {
		p = &YanFireEconomyPlayer{Cities: map[int64]*YanFireYield{}}
		w.Players[id] = p
	}
	if p.TaskDay != day || p.Finished == nil {
		p.TaskDay = day
		p.Finished = map[int64]bool{}
		p.Claimed = map[int64]bool{}
	}
	return p
}
func (e *Engine) yanFireEconomyTick(b *YanFireBattle, now int64) {
	w := yanFireEconomy(b)
	now = min(now, b.Period+106*3600)
	if now < w.Through {
		return
	}
	day := (now + 8*3600) / 86400
	for _, member := range b.Players {
		if member.Entered == 0 || member.Entered > now {
			continue
		}
		p := yanFireEconomyPlayer(b, member.ID, day)
		elapsed := max(int64(0), now-max(w.Through, member.Entered))
		for id, tile := range b.Tiles {
			if tile.Camp != member.Camp {
				continue
			}
			row := e.Config.Get("YanFireCity", id)
			if row == nil || row.N("type") == 7 || row.N("type") == 9 {
				continue
			}
			if p.Cities[id] == nil {
				p.Cities[id] = &YanFireYield{}
			}
			p.Cities[id].Fame += elapsed * max(int64(0), row.N("produce"))
			p.Cities[id].Arm += elapsed * max(int64(0), row.N("produce_add_arm_item"))
			// Local daily task: hold an ordinary non-home city while enlisted.
			if id == 1069 || id == 1029 || id == 1104 {
				p.Finished[id] = true
			}
		}
	}
	w.Through = now
}
func (e *Engine) yanFireEconomyProject(actor *storage.Role, b *YanFireBattle, p *YanFireEconomyPlayer) {
	for _, row := range e.Config.Tables["YanFireCity"] {
		id := row.N("tid")
		if id != 1069 && id != 1029 && id != 1104 {
			continue
		}
		actor.Set(Key(38195, id), true)
		actor.Set(Key(43195, id), p.Finished[id])
		actor.Set(Key(39195, id), p.Claimed[id])
	}
}
func (e *Engine) YanFireEconomyCommand(shared, actor *storage.Role, op string, id int64, tiles []int64) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	b, err := e.yanFireBattle(shared, period)
	if err != nil {
		return nil, err
	}
	if e.Sec() < period+34*3600 || e.Sec() >= period+107*3600 {
		return nil, Deny("city economy is outside its claim window")
	}
	e.yanFireEconomyTick(b, min(e.Sec(), period+106*3600))
	p := yanFireEconomyPlayer(b, actor.ID, (min(e.Sec(), period+106*3600)+8*3600)/86400)
	member := b.Players[actor.Account]
	ids := []int64{}
	for id := range p.Cities {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	list := []any{}
	total, arm := int64(0), int64(0)
	for _, tile := range ids {
		yield := p.Cities[tile]
		row := e.Config.Get("YanFireCity", tile)
		rate, armRate := int64(0), int64(0)
		if b.Tiles[tile].Camp == member.Camp {
			rate = row.N("produce")
			armRate = row.N("produce_add_arm_item")
		}
		total += yield.Fame / 60
		arm += yield.Arm / 60
		if rate > 0 || armRate > 0 || yield.Fame >= 60 || yield.Arm >= 60 {
			list = append(list, map[string]any{"tileTid": tile, "num": yield.Fame / 60, "rate": rate, "addArmItemNum": yield.Arm / 60, "addArmItemRate": armRate})
		}
	}
	var out any
	switch op {
	case "reputationInfo":
		out = map[string]any{"cityList": list}
	case "getRedPoint":
		available := false
		for tile, done := range p.Finished {
			if done && !p.Claimed[tile] {
				available = true
				break
			}
		}
		plot, err := yanFireGiftAvailable(shared, period, member.Camp, actor.ID)
		if err != nil {
			return nil, err
		}
		out = map[string]any{"plotReward": plot, "cityReward": available, "canReceiveReputationNum": total}
	case "receiveReputationReward":
		if total == 0 && arm == 0 {
			return nil, Deny("no city production available")
		}
		award := NewAward()
		if err = e.grantYanFireInventory(actor, award, 161003, total); err != nil {
			return nil, err
		}
		if err = e.grantYanFireInventory(actor, award, 161002, arm); err != nil {
			return nil, err
		}
		for _, yield := range p.Cities {
			yield.Fame %= 60
			yield.Arm %= 60
		}
		out = award
	case "getTaskStrategicReward":
		if len(tiles) == 0 || len(tiles) > 200 {
			return nil, Deny("invalid strategic city selection")
		}
		seen := map[int64]bool{}
		for _, tile := range tiles {
			if seen[tile] || !p.Finished[tile] || p.Claimed[tile] {
				return nil, Deny("strategic city task not claimable")
			}
			seen[tile] = true
		}
		award := NewAward()
		// Local per-city daily reward, advertised in all six type preview slots.
		if err = e.grantYanFireInventory(actor, award, 161006, int64(len(tiles))); err != nil {
			return nil, err
		}
		for _, tile := range tiles {
			p.Claimed[tile] = true
		}
		out = award
	default:
		return nil, Deny("unknown city economy operation")
	}
	e.yanFireEconomyProject(actor, b, p)
	if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	return out, nil
}

// Only verified yanFire inventory IDs are allowed; unrelated Item.type=5
// activities retain their dedicated grant semantics.
func (e *Engine) grantYanFireInventory(actor *storage.Role, award *Award, id, count int64) error {
	if id < 161001 || id > 161006 || count < 0 || count > 9007199254740991 || e.Config.Get("Item", id).N("type") != 5 {
		return Deny("invalid yan fire inventory award")
	}
	if count == 0 {
		return nil
	}
	current, total := Get(actor, Key(13005, id)), Get(actor, Key(2005, id))
	if current < 0 || total < 0 || current > 9007199254740991-count || total > 9007199254740991-count {
		return Deny("yan fire inventory overflow")
	}
	actor.Set(Key(13005, id), current+count)
	actor.Set(Key(2005, id), total+count)
	award.IDs = append(award.IDs, Key(13005, id))
	award.Counts = append(award.Counts, count)
	return nil
}
