package gameplay

import (
	"fmt"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const territoryEnergyLimit int64 = 3
const territoryEnergySeconds int64 = 300
const territoryAttackCost int64 = 10
const territoryGiantReward int64 = 1
const territoryLeaderReward int64 = 2

type territoryEnergy struct {
	Period, Round, Union, Energy, Paid, Total, Anchor int64
}

func (e *Engine) territoryEnergyState(actor *storage.Role, union int64) (*territoryEnergy, error) {
	p, _, _ := e.activityPeriod()
	round, _ := e.unionAreaWarStage()
	s, err := readPrivate[*territoryEnergy](actor, "union-area-war:energy")
	if err != nil {
		return nil, err
	}
	now := e.Now().Unix()
	if s == nil || s.Period != p || s.Round != round || s.Union != union {
		s = &territoryEnergy{Period: p, Round: round, Union: union, Anchor: now}
	}
	if now > s.Anchor {
		ticks := (now - s.Anchor) / territoryEnergySeconds
		s.Energy = min(territoryEnergyLimit, s.Energy+ticks)
		s.Anchor += ticks * territoryEnergySeconds
		if s.Energy == territoryEnergyLimit {
			s.Anchor = now
		}
	}
	return s, nil
}
func territoryEnergyWire(s *territoryEnergy) map[string]any {
	return map[string]any{"energy": s.Energy, "attackCount": s.Paid, "attackTotalCount": s.Total, "lastRecoveryEnergyTime": s.Anchor * 1000}
}

type territoryGiant struct {
	Tid    int64 `json:"tid" msgpack:"tid"`
	Skin   int64 `json:"skinId" msgpack:"skinId"`
	HP     int64 `json:"hp" msgpack:"hp"`
	MaxHP  int64 `json:"maxHp" msgpack:"maxHp"`
	InitHP int64 `json:"initHp" msgpack:"initHp"`
}
type territoryRoster struct {
	Giants []territoryGiant
	Attack int64
}

// Freeze real owned giants on first battle contact in each round. Existing
// defender damage is assigned in tid order; migration never restores HP.
func (e *Engine) territoryFreeze(shared, role *storage.Role, d *UnionAreaWarDefender, period, round, server int64) (*territoryRoster, string, error) {
	key := fmt.Sprintf("union-area-war:roster:%d:%d:%d", server, round, role.ID)
	type saved struct {
		Period int64
		Roster territoryRoster
	}
	old, err := readPrivate[*saved](shared, key)
	if err != nil {
		return nil, key, err
	}
	if old != nil && old.Period == period {
		return &old.Roster, key, nil
	}
	ids := []int64{}
	for _, r := range e.Config.Tables["Giant"] {
		id := r.N("tid")
		if Get(role, Key(1022, id)) > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return nil, key, Deny("territory real giant roster required")
	}
	roster := territoryRoster{Giants: []territoryGiant{}}
	weights := []int64{}
	sum := new(big.Int)
	for _, id := range ids {
		g, er := e.combatGiant(role, id, 1)
		if er != nil {
			return nil, key, er
		}
		if g.MaxHP <= 0 {
			return nil, key, Deny("territory invalid giant HP")
		}
		weights = append(weights, g.MaxHP)
		sum.Add(sum, big.NewInt(g.MaxHP))
		roster.Attack = min(int64(1000000000), roster.Attack+min(int64(1000000000), g.Attack))
		roster.Giants = append(roster.Giants, territoryGiant{Tid: id, Skin: g.Skin})
	}
	assigned := int64(0)
	for i := range roster.Giants {
		n := new(big.Int).Mul(big.NewInt(d.MaxHP), big.NewInt(weights[i]))
		n.Div(n, sum)
		hp := n.Int64()
		if i == len(roster.Giants)-1 {
			hp = d.MaxHP - assigned
		}
		roster.Giants[i].MaxHP = hp
		roster.Giants[i].HP = hp
		assigned += hp
	}
	damage := d.MaxHP - d.LeftHP
	for i := range roster.Giants {
		take := min(damage, roster.Giants[i].HP)
		roster.Giants[i].HP -= take
		damage -= take
	}
	if err = writePrivate(shared, key, &saved{Period: period, Roster: roster}); err != nil {
		return nil, key, err
	}
	return &roster, key, nil
}

func (e *Engine) UnionAreaWarAttack(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	return e.unionAreaWarAttackBudget(shared, actor, players, args, 0)
}
func (e *Engine) unionAreaWarAttackBudget(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row, sponsoredBudget int64) (any, error) {
	if args.N("activityId") != 820 || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 1022)) == 0 {
		return nil, Deny("territory attack locked")
	}
	_, phase := e.unionAreaWarStage()
	if phase != 3 {
		return map[string]any{"ret": int64(6008)}, nil
	}
	base, err := e.UnionAreaWarScene(shared, actor, players, "fight_scene", gameconfig.Row{"activityId": 820, "defendUnionId": args.N("defendUnionId")})
	if err != nil {
		return nil, err
	}
	scene := base.(map[string]any)["sceneData"].(map[string]any)
	state, err := readPrivate[*UnionAreaWarSceneState](actor, "union-area-war:scene")
	if err != nil {
		return nil, err
	}
	if state == nil {
		return nil, Deny("territory scene missing")
	}
	cityKey := fmt.Sprintf("union-area-war:city:%d:%d", state.ServerID, state.Target)
	city, err := readPrivate[*UnionAreaWarCity](shared, cityKey)
	if err != nil {
		return nil, err
	}
	if city == nil {
		return nil, Deny("territory city missing")
	}
	cityRemaining := int64(0)
	for _, d := range city.Defenders {
		if d.LeftHP < 0 || d.LeftHP > d.MaxHP {
			return nil, Deny("territory defender HP invalid")
		}
		cityRemaining += d.LeftHP
	}
	if cityRemaining != city.CurHP {
		return nil, Deny("territory city HP mismatch")
	}
	if city.CurHP <= 0 {
		return map[string]any{"ret": int64(6005), "sceneData": scene}, nil
	}
	var defender *UnionAreaWarDefender
	for i := range city.Defenders {
		if city.Defenders[i].RoleID == args.N("defendId") {
			defender = &city.Defenders[i]
		}
	}
	if defender == nil {
		return nil, Deny("territory unknown defender")
	}
	if defender.LeftHP <= 0 {
		return map[string]any{"ret": int64(6007), "sceneData": scene}, nil
	}
	if state.Defender != defender.RoleID {
		return nil, Deny("territory call required")
	}
	var target *storage.Role
	for _, r := range players {
		if r.ID == defender.RoleID {
			target = r
			break
		}
	}
	if target == nil {
		return nil, ErrUnionParticipants
	}
	roster, key, err := e.territoryFreeze(shared, target, defender, state.Period, state.Round, state.ServerID)
	if err != nil {
		return nil, err
	}
	own, err := readPrivate[*UnionAreaWarCity](shared, fmt.Sprintf("union-area-war:city:%d:%d", state.ServerID, state.UnionID))
	if err != nil {
		return nil, err
	}
	if own == nil {
		return nil, Deny("territory own city missing")
	}
	var ownDef *UnionAreaWarDefender
	for i := range own.Defenders {
		if own.Defenders[i].RoleID == actor.ID {
			ownDef = &own.Defenders[i]
		}
	}
	if ownDef == nil {
		return nil, Deny("territory attacker missing")
	}
	atk, _, err := e.territoryFreeze(shared, actor, ownDef, state.Period, state.Round, state.ServerID)
	if err != nil {
		return nil, err
	}
	remaining := int64(0)
	for _, g := range roster.Giants {
		remaining += g.HP
	}
	if remaining != defender.LeftHP {
		return nil, Deny("territory roster HP mismatch")
	}
	energy, err := e.territoryEnergyState(actor, state.UnionID)
	if err != nil {
		return nil, err
	}
	if sponsoredBudget == 0 {
		if energy.Energy > 0 {
			energy.Energy--
		} else {
			if err = Spend(actor, 101000, territoryAttackCost); err != nil {
				return nil, err
			}
			energy.Paid++
		}
	}
	energy.Total++
	budget := atk.Attack
	if sponsoredBudget > 0 {
		budget = sponsoredBudget
	}
	if budget <= 0 {
		return nil, Deny("territory no attack power")
	}
	damage := min(budget, min(defender.LeftHP, city.CurHP))
	left := damage
	hurt := []territoryGiant{}
	kills := int64(0)
	for i := range roster.Giants {
		g := &roster.Giants[i]
		if g.HP <= 0 || left == 0 {
			continue
		}
		g.InitHP = g.HP
		take := min(left, g.HP)
		g.HP -= take
		left -= take
		hurt = append(hurt, *g)
		if g.HP == 0 {
			kills++
		}
	}
	defender.LeftHP -= damage
	city.CurHP -= damage
	reward := kills * territoryGiantReward
	if defender.LeftHP == 0 {
		reward += territoryLeaderReward
	}
	leaders := int64(0)
	if defender.LeftHP == 0 {
		leaders = 1
	}
	if err = e.territoryRecordDamage(shared, state, actor.ID, damage, kills, leaders, city.CurHP+damage); err != nil {
		return nil, err
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, reward); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, key, &struct {
		Period int64
		Roster territoryRoster
	}{state.Period, *roster}); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, cityKey, city); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "union-area-war:energy", energy); err != nil {
		return nil, err
	}
	scene["playerInfo"] = territoryEnergyWire(energy)
	scene["defenderInfo"] = defender
	scene["areaInfo"].(map[string]any)["curHp"] = city.CurHP
	giantIDs := []int64{}
	for _, g := range roster.Giants {
		if g.HP > 0 {
			giantIDs = append(giantIDs, g.Tid)
		}
	}
	info := map[string]any{"roleId": defender.RoleID, "maxHp": defender.MaxHP, "leftHp": defender.LeftHP, "hurtHp": hurt, "giantList": giantIDs}
	return map[string]any{"ret": int64(0), "defendUnionId": state.Target, "sceneData": scene, "playerInfo": []any{info}, "attackValue": budget, "realDamage": damage, "awardData": award}, nil
}
