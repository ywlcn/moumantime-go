package gameplay

import (
	"shiguang/pkg/storage"
)

// Only owner and configuration IDs are authoritative request fields. The
// original editor sends the entire displayed candidate, including statistics.
type TeamPveFormationInput struct {
	Giants []TeamPveGiant
	Pets   []TeamPvePet
	Ploys  []TeamPvePloy
	CarID  int64
}

func (e *Engine) teamPveBuildFormation(team *teamPveRecord, input TeamPveFormationInput, roles map[string]*storage.Role) (*TeamPveFightTeam, error) {
	if len(input.Giants) != 25 || len(input.Pets) != 3 || len(input.Ploys) != 3 || input.CarID < 0 {
		return nil, Deny("invalid team pve formation slots")
	}
	out := &TeamPveFightTeam{GiantList: make([]TeamPveGiant, 25), PetList: make([]TeamPvePet, 3), PloyList: make([]TeamPvePloy, 3), CarTid: input.CarID}
	member := func(id int64) *TeamPveMember {
		index := teamPveMemberIndex(team, id)
		if index < 0 {
			return nil
		}
		return &team.Team.Teammate[index]
	}
	counts := map[int64]int64{}
	giants := map[[2]int64]bool{}
	for i, g := range input.Giants {
		if g.PlayerID == 0 && g.Tid == 0 {
			continue
		}
		m := member(g.PlayerID)
		if g.PlayerID <= 0 || g.Tid <= 0 || m == nil || giants[[2]int64{g.PlayerID, g.Tid}] {
			return nil, Deny("invalid or duplicate team pve giant owner")
		}
		counts[g.PlayerID]++
		if counts[g.PlayerID] > e.Config.Constants.N("TEAM_PVE_GAINT_NUM") {
			return nil, Deny("team pve per-player giant limit")
		}
		found := false
		for _, actual := range m.FightTeam.GiantList {
			if actual.Tid == g.Tid && actual.PlayerID == g.PlayerID {
				if actual.Power < 0 || out.Power > 9007199254740991-actual.Power {
					return nil, Deny("team pve formation power overflow")
				}
				out.GiantList[i] = actual
				out.Power += actual.Power
				found = true
				break
			}
		}
		if !found {
			return nil, Deny("team pve giant not owned by teammate")
		}
		giants[[2]int64{g.PlayerID, g.Tid}] = true
	}
	pets := map[int64]bool{}
	for i, p := range input.Pets {
		if p.PlayerID == 0 && p.PetTid == 0 {
			continue
		}
		m := member(p.PlayerID)
		if p.PlayerID <= 0 || p.PetTid <= 0 || m == nil || pets[p.PetTid] {
			return nil, Deny("invalid or duplicate team pve pet owner")
		}
		found := false
		for _, actual := range m.FightTeam.PetList {
			if actual.PetTid == p.PetTid && actual.PlayerID == p.PlayerID {
				out.PetList[i] = actual
				found = true
				break
			}
		}
		if !found {
			return nil, Deny("team pve pet not owned by teammate")
		}
		pets[p.PetTid] = true
	}
	for _, p := range out.PetList {
		if !e.Config.Get("Pet", p.PetTid).B("holy") {
			continue
		}
		owner := roles[team.Accounts[p.PlayerID]]
		if owner == nil {
			return nil, Deny("holy owner missing")
		}
		if _, _, err := e.holyCount(owner, p.PetTid); err != nil {
			return nil, err
		}
		for _, other := range out.PetList {
			if other.PlayerID == p.PlayerID && other.PetTid != 0 && Get(owner, Key(47071, p.PetTid)) == other.PetTid {
				return nil, Deny("holy pet and owned follower cannot both be deployed")
			}
		}
	}
	for i, p := range input.Ploys {
		if p.PlayerID == 0 && p.PloyTid == 0 {
			continue
		}
		m := member(p.PlayerID)
		if p.PlayerID <= 0 || p.PloyTid <= 0 || m == nil || (!e.ployNormal(p.PloyTid) && e.ployMythType(p.PloyTid) != 1) || e.Config.Get("Ploy", p.PloyTid).N("childType") != int64(i+1) {
			return nil, Deny("invalid or unsupported team pve strategy slot")
		}
		found := false
		for _, actual := range m.FightTeam.PloyList {
			if actual.PloyTid == p.PloyTid && actual.PlayerID == p.PlayerID {
				out.PloyList[i] = actual
				found = true
				break
			}
		}
		if !found {
			return nil, Deny("team pve strategy not owned by teammate")
		}
	}
	if input.CarID != 0 {
		captain := roles[team.Accounts[team.Team.Captain]]
		if captain == nil || captain.ID != team.Team.Captain || Get(captain, 2098) != input.CarID || Get(captain, Key(1098, input.CarID)) == 0 || e.Config.Get("Car", input.CarID) == nil {
			return nil, Deny("team pve car must be captain's equipped owned car")
		}
	}
	return out, nil
}

// Membership changes cannot leave another player's selection in the saved
// formation. Values are refreshed from actual current member candidates.
func (e *Engine) teamPvePruneFormation(team *teamPveRecord) error {
	if team == nil || team.Team.FightTeam == nil {
		return nil
	}
	f := team.Team.FightTeam
	f.Power = 0
	for i, g := range f.GiantList {
		f.GiantList[i] = TeamPveGiant{}
		index := teamPveMemberIndex(team, g.PlayerID)
		if index < 0 {
			continue
		}
		for _, actual := range team.Team.Teammate[index].FightTeam.GiantList {
			if actual.Tid == g.Tid {
				if actual.Power < 0 || f.Power > 9007199254740991-actual.Power {
					return Deny("team pve formation power overflow")
				}
				f.GiantList[i] = actual
				f.Power += actual.Power
				break
			}
		}
	}
	for i, p := range f.PetList {
		f.PetList[i] = TeamPvePet{}
		index := teamPveMemberIndex(team, p.PlayerID)
		if index < 0 {
			continue
		}
		for _, actual := range team.Team.Teammate[index].FightTeam.PetList {
			if actual.PetTid == p.PetTid {
				f.PetList[i] = actual
				break
			}
		}
	}
	for i, p := range f.PloyList {
		f.PloyList[i] = TeamPvePloy{}
		index := teamPveMemberIndex(team, p.PlayerID)
		if index < 0 {
			continue
		}
		for _, actual := range team.Team.Teammate[index].FightTeam.PloyList {
			if actual.PloyTid == p.PloyTid {
				f.PloyList[i] = actual
				break
			}
		}
	}
	index := teamPveMemberIndex(team, team.Team.Captain)
	if index < 0 || team.Team.Teammate[index].FightTeam.CarTid != f.CarTid {
		f.CarTid = 0
	}
	return nil
}
