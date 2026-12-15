package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) westLandEnergyCap() int64 {
	return gameconfig.Number(e.Config.Get("Item", teamWestLandEnergyID).A("effect_param")[1])
}
func (e *Engine) westLandEnergyInterval() int64 {
	return gameconfig.Number(e.Config.Get("Item", teamWestLandEnergyID).A("effect_param")[0])
}

// Explorer.LastRecover is the only recovery clock. Item attributes are only
// projections for the original effect-11 client timer.
func (e *Engine) westLandRecover(x *TeamWestLandExplorer) {
	now := e.Sec()
	if now < x.LastRecover {
		return
	}
	if x.Energy >= e.westLandEnergyCap() {
		x.LastRecover = now
		return
	}
	interval := e.westLandEnergyInterval()
	ticks := (now - x.LastRecover) / interval
	step := gameconfig.Number(e.Config.Get("Item", teamWestLandEnergyID).A("effect_param")[3])
	x.Energy = min(e.westLandEnergyCap(), x.Energy+min(e.westLandEnergyCap(), ticks)*step)
	x.LastRecover += ticks * interval
}
func (e *Engine) westLandProjectEnergy(actor *storage.Role, x *TeamWestLandExplorer) {
	actor.Set(Key(13005, teamWestLandEnergyID), x.Energy)
	actor.Set(Key(4005, teamWestLandEnergyID), x.LastRecover)
	actor.Set(Key(5005, teamWestLandEnergyID), e.westLandEnergyCap())
	actor.Set(Key(14005, teamWestLandEnergyID), e.westLandEnergyInterval())
}

func (e *Engine) TeamWestLandRecoverItem(world, actor *storage.Role) error {
	if actor.ID <= 0 || actor.Account == "" || Get(actor, Key(2004, 8030)) == 0 {
		return Deny("teamWestLand recovery locked")
	}
	if err := e.EnsureTeamWestLandLocalRules(world); err != nil {
		return err
	}
	rules, err := TeamWestLandBoundTeamRules(world)
	if err != nil {
		return err
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return err
	}
	// A published activity is polled before joining. Do not create membership,
	// explorer, or grant energy merely because the generic timer fired.
	x := &TeamWestLandExplorer{LastRecover: e.Sec(), Energy: Get(actor, Key(13005, teamWestLandEnergyID))}
	u := p.Users[actor.ID]
	if p.Begin == rules.Begin && e.Sec() >= rules.Begin && e.Sec() < rules.End && u != nil && u.Account == actor.Account {
		if team := p.Teams[u.Team]; team != nil && team.Members[actor.ID] == actor.Account {
			if saved := team.Explorers[actor.ID]; saved != nil {
				x = saved
				e.westLandRecover(x)
			}
		}
	}
	e.westLandProjectEnergy(actor, x)
	if u != nil && p.Begin == rules.Begin {
		return writePrivate(world, TeamWestLandWorldKey, p)
	}
	return nil
}
