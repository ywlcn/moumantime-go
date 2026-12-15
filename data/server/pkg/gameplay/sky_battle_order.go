package gameplay

import "shiguang/pkg/storage"

// Preserve explicit empty slots. Repair removed members and fill newly joined
// members in free slots; older teams default to captain first, then join order.
func skyBattleOrderSlots(t *SkyBattleTeam, saved []int64) []int64 {
	out := make([]int64, 3)
	seen := map[int64]bool{}
	for i, id := range saved {
		if i < 3 && id > 0 && skyBattleFindMember(t, id) >= 0 && !seen[id] {
			out[i] = id
			seen[id] = true
		}
	}
	ids := []int64{t.Captain}
	for _, m := range t.Members {
		if m.PlayerID != t.Captain {
			ids = append(ids, m.PlayerID)
		}
	}
	for _, id := range ids {
		if !seen[id] && skyBattleFindMember(t, id) >= 0 {
			for i := range out {
				if out[i] == 0 {
					out[i] = id
					seen[id] = true
					break
				}
			}
		}
	}
	return out
}

func (e *Engine) SkyBattleSetOrder(shared, actor *storage.Role, activity, typ int64, order []int64) (any, *SkyBattleTeamChange, error) {
	if activity != SkyBattleActivityID || Get(actor, Key(2004, 8029)) == 0 || (typ != 1 && typ != 2) || len(order) != 3 {
		return nil, nil, Deny("invalid sky battle order")
	}
	stage := e.skyBattleSchedule()
	// Local activity has no live combat engine yet. Orders are editable during
	// formation/points stages; no fake fight, knockout or settlement is produced.
	if stage != 2 && stage != 3 {
		return nil, nil, Deny("sky battle order stage closed")
	}
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, nil, err
	}
	team := w.Teams[w.Membership[actor.ID]]
	if team == nil || team.Controller != actor.ID {
		return nil, nil, Deny("sky battle controller required")
	}
	seen := map[int64]bool{}
	for _, id := range order {
		if id == 0 {
			continue
		}
		if id < 0 || seen[id] || skyBattleFindMember(team, id) < 0 {
			return nil, nil, Deny("invalid sky battle order member")
		}
		seen[id] = true
	}
	if len(seen) != len(team.Members) {
		return nil, nil, Deny("sky battle order omits member")
	}
	if typ == 1 {
		team.AttackOrder = append([]int64(nil), order...)
	} else {
		team.DefendOrder = append([]int64(nil), order...)
	}
	if err = writePrivate(shared, skyBattleTeamKey, w); err != nil {
		return nil, nil, err
	}
	if err = e.skyBattleControllerActive(shared, team.ID); err != nil {
		return nil, nil, err
	}
	change := &SkyBattleTeamChange{Type: 6, Target: actor.ID, Operator: actor.ID, Accounts: map[int64]string{}}
	for _, member := range team.Members {
		change.Accounts[member.PlayerID] = member.Account
	}
	return map[string]any{"team": skyBattleTeamView(team, team.Captain == actor.ID)}, change, nil
}
