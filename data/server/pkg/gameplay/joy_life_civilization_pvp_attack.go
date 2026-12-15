package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Combat uses durable entry equipment snapshots. Local rule: deterministic base
// attack damage, no unverified random affixes, no currency or score minting.
func (e *Engine) joyCivilPVPAttackCommand(world, actor *storage.Role, roles map[string]*storage.Role, args gameconfig.Row) (any, []string, []string, error) {
	_, _, battle, _ := e.joyCivilPVPClock()
	if e.Sec() < battle {
		return nil, nil, nil, Deny("pvp preparation; attack unavailable")
	}
	view, changed, notify, err := e.JoyLifeCivilPVPEntryCommand(world, actor, roles, "getPlaceInfo", args)
	if err != nil {
		return nil, nil, nil, err
	}
	book, err := e.joyCivilPVPBook(world, Get(actor, 1061))
	if err != nil {
		return nil, nil, nil, err
	}
	round, _, _, _ := e.joyCivilPVPClock()
	r := book.Rounds[round]
	if r.Ended {
		return nil, nil, nil, Deny("pvp round ended")
	}
	now := e.joyLifeNowMS()
	a, b := r.Members[actor.ID], r.Members[args.N("attackUserId")]
	mounts, err := e.joyCivilMountWorld(world, Get(actor, 1061))
	if err != nil {
		return nil, nil, nil, err
	}
	bm := mounts.Members[args.N("attackUserId")]
	if a == nil || b == nil || bm == nil || bm.Rank < 1 || bm.Rank > 100 || bm.Sect != b.Camp || a.ID == b.ID || a.Camp == b.Camp || e.joyCivilRow("JoylifePvpPlace", 263, a.Place) == nil || e.joyCivilRow("JoylifePvpPlace", 263, a.Place).N("type") != 5 || a.Place != b.Place || !joyPVPVisible(a, now) || !joyPVPVisible(b, now) || gameconfig.Number(a.Property["hp"]) <= 0 || gameconfig.Number(b.Property["hp"]) <= 0 || now < a.ReviveMS || now < b.ReviveMS {
		return nil, nil, nil, Deny("invalid pvp attack target")
	}
	speed := gameconfig.Number(a.Property["attackSpeed"])
	if speed <= 0 {
		speed = 1000
	}
	interval := int64(math.Ceil(1000000 / float64(speed)))
	if interval < 100 {
		interval = 100
	}
	if interval > 2000 {
		interval = 2000
	}
	if a.AttackMS != 0 && now < a.AttackMS+interval {
		return nil, nil, nil, Deny("pvp attack cooldown")
	}
	ax, er := joyPVPFloat(a.Position["x"])
	if er != nil {
		return nil, nil, nil, er
	}
	ay, er := joyPVPFloat(a.Position["y"])
	if er != nil {
		return nil, nil, nil, er
	}
	bx, er := joyPVPFloat(b.Position["x"])
	if er != nil {
		return nil, nil, nil, er
	}
	by, er := joyPVPFloat(b.Position["y"])
	if er != nil {
		return nil, nil, nil, er
	}
	radius := func(p *JoyLifePVPParticipant) float64 {
		state := gameconfig.Number(p.Property["stateId"])
		if state >= 3001 {
			return 40
		}
		if state >= 2001 {
			return 35
		}
		return 30
	}
	if math.Hypot(ax-bx, ay-by) > 30+radius(a)+radius(b) {
		return nil, nil, nil, Deny("pvp target out of range")
	}
	damage := gameconfig.Number(a.Property["attack"])
	hp := gameconfig.Number(b.Property["hp"])
	if damage <= 0 {
		return nil, nil, nil, Deny("pvp attack snapshot unavailable")
	}
	if damage > hp {
		damage = hp
	}
	a.AttackMS = now
	a.LastMS = now
	b.Property["hp"] = hp - damage
	b.HitSeq++
	hit := map[string]any{"attackUserId": a.ID, "attackedUserId": b.ID, "attackHp": a.Property["hp"], "attackedHp": hp - damage, "hp": damage, "suckHp": int64(0), "crit": false, "dodge": false}
	attacker := joyPVPRoomUser(a)
	if hp == damage {
		a.Kills++
		a.LifeKills++
		joyPVPKillNotice(r, a, b, now)
		b.ReviveMS = now + 10000
		b.Place = b.Camp
		b.TransferMS = b.ReviveMS
		b.Position = joyPVPPosition(750, 900, 0, 0, now)
		b.MotionMS = now
		b.MoveBudget = 5
	}
	totalKills, totalSeizes, totalSeizeScore := int64(0), int64(0), int64(0)
	for _, history := range book.Rounds {
		if member := history.Members[b.ID]; member != nil {
			totalKills += member.Kills
			totalSeizes += member.Seizes
			totalSeizeScore += member.SeizeScore
		}
	}
	score := func(k, seizes, points int64) any {
		return map[string]any{"kill": k, "killScore": int64(0), "seize": seizes, "seizeScore": points}
	}
	b.FailMsg = map[string]any{"battleScore": score(b.LifeKills, b.LifeSeizes, b.LifeSeizeScore), "totalBattleScore": score(totalKills, totalSeizes, totalSeizeScore), "pvpUserData": joyCivilPVPUser(b), "attackUserData": attacker, "attack": hit}
	if hp == damage {
		b.LifeKills = 0
		b.LifeSeizes = 0
		b.LifeSeizeScore = 0
	}
	if err = writePrivate(world, joyCivilPVPKey(Get(actor, 1061)), book); err != nil {
		return nil, nil, nil, err
	}
	return map[string]any{"attackTime": now, "attack": hit, "attackScore": int64(0), "camp": view.(map[string]any)["camp"]}, changed, notify, nil
}
