package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Scene selection is local persistent state. It does not resolve attacks.
type UnionAreaWarSceneState struct {
	Period, ServerID, UnionID, Round, Target, Defender int64
}

func (e *Engine) UnionAreaWarScene(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if op == "attack" {
		return e.UnionAreaWarAttack(shared, actor, players, args)
	}
	if op != "fight_scene" && op != "call" {
		return nil, Deny("territory combat resolution unavailable")
	}
	if args.N("activityId") != 820 || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 1022)) == 0 {
		return nil, Deny("territory scene locked")
	}
	if op == "fight_scene" && (args.N("dataType") != 0 || args.N("currentDefender") != 0) {
		return nil, Deny("territory scene mode unavailable")
	}
	round, phase := e.unionAreaWarStage()
	if phase != 3 {
		return nil, Deny("territory scene outside battle phase")
	}
	server := Get(actor, 1061)
	w, err := e.unionAreaWarWorld(shared, players, server)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	target := u.Guilds[args.N("defendUnionId")]
	if own == nil || target == nil || own.ID == target.ID || target.ID < 1000 || own.Members[actor.ID].Account != actor.Account || own.Members[actor.ID].Joined > w.Period+86400 {
		return nil, Deny("territory enemy qualification required")
	}
	ownIndex, targetIndex := -1, -1
	for i := range w.Entries {
		if int64(i) >= unionAreaWarCutoff {
			break
		}
		row := &w.Entries[i]
		if row.Union == own.ID && row.Members[actor.ID] == actor.Account {
			ownIndex = i
		}
		if row.Union == target.ID {
			targetIndex = i
		}
	}
	if w.Frozen == 0 || ownIndex < 0 || targetIndex < 0 || ownIndex/7 != targetIndex/7 {
		return nil, Deny("territory enemy outside frozen group")
	}
	rounds, err := e.unionAreaWarAdvanceRound(shared, w, players)
	if err != nil {
		return nil, err
	}
	ownCity, err := e.unionAreaWarEnsureCity(shared, w, players, own, &w.Entries[ownIndex])
	if err != nil {
		return nil, err
	}
	city, err := e.unionAreaWarEnsureCity(shared, w, players, target, &w.Entries[targetIndex])
	if err != nil {
		return nil, err
	}
	if round == 3 && (!ownCity.Up || !city.Up) {
		return nil, Deny("territory final qualification required")
	}
	eligible := false
	for _, d := range ownCity.Defenders {
		if d.RoleID == actor.ID {
			eligible = true
		}
	}
	if !eligible {
		return nil, Deny("territory attacker outside frozen roster")
	}
	key := "union-area-war:scene"
	state, err := readPrivate[*UnionAreaWarSceneState](actor, key)
	if err != nil {
		return nil, err
	}
	if state == nil || state.Period != w.Period || state.ServerID != server || state.UnionID != own.ID || state.Round != round {
		state = &UnionAreaWarSceneState{Period: w.Period, ServerID: server, UnionID: own.ID, Round: round}
	}
	if state.Target != target.ID {
		state.Target = target.ID
		state.Defender = 0
	}
	var selected *UnionAreaWarDefender
	for i := range city.Defenders {
		d := &city.Defenders[i]
		if d.RoleID == state.Defender && d.LeftHP > 0 {
			selected = d
		}
	}
	if selected == nil {
		state.Defender = 0
	}
	if op == "call" {
		if city.CurHP <= 0 {
			return nil, Deny("territory enemy city destroyed")
		}
		if selected == nil {
			for i := range city.Defenders {
				if city.Defenders[i].LeftHP > 0 {
					selected = &city.Defenders[i]
					state.Defender = selected.RoleID
					break
				}
			}
		}
		if selected == nil {
			return nil, Deny("territory enemy defenders exhausted")
		}
	}
	if err = writePrivate(actor, key, state); err != nil {
		return nil, err
	}
	if op == "call" {
		return map[string]any{"defenderInfo": selected}, nil
	}
	rank := int64(0)
	for _, r := range rounds.Results[round] {
		if r.Union == city.UnionID {
			rank = r.Rank
		}
	}
	energy, err := e.territoryEnergyState(actor, own.ID)
	if err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "union-area-war:energy", energy); err != nil {
		return nil, err
	}
	scene := map[string]any{"defendUnionId": target.ID, "areaInfo": map[string]any{"hp": city.HP, "curHp": city.CurHP, "groupRank": rank, "baseData": map[string]any{"unionId": target.ID, "name": target.Name, "flag": target.Flag, "serverId": server}}, "playerInfo": territoryEnergyWire(energy)}
	if selected != nil {
		scene["defenderInfo"] = selected
	}
	return map[string]any{"sceneData": scene}, nil
}
