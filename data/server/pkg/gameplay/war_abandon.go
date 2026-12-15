package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"time"
)

func (e *Engine) WarDeleteCity(shared, actor *storage.Role, roles map[string]*storage.Role, city int64) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	if g.WarCommand == nil || !g.WarCommand.Commanders[actor.ID] {
		return nil, Deny("actual commander required")
	}
	now := e.Sec()
	weekday := int64(time.Unix(now, 0).In(time.FixedZone("server", 28800)).Weekday())
	if weekday == 0 {
		weekday = 7
	}
	rest := false
	for _, v := range e.Config.Constants.A("WAR_DAY_REST") {
		if gameconfig.Number(v) == weekday {
			rest = true
		}
	}
	hours := e.Config.Constants.A("WAR_FIGHT_TIME")
	if len(hours) != 2 {
		return nil, Deny("war schedule unavailable")
	}
	second := (now + 28800) % 86400
	if Get(actor, 16042) == 12 && !rest && second >= gameconfig.Number(hours[0]) && second <= gameconfig.Number(hours[1]) {
		return nil, Deny("cannot abandon during fighting hours")
	}
	w, err := readWarTerritory(shared)
	if err != nil {
		return nil, err
	}
	c := w.Cities[city]
	if c == nil || c.Round != Get(actor, 63041) || c.Owner != g.ID || e.Config.Get("WarCity", city).N("map") != Get(actor, 71041) {
		return nil, Deny("guild does not own city")
	}
	// Local abandonment requires residents and active operations to clear first;
	// no forced teleport, troop destruction, or fabricated battle is produced.
	for _, r := range roles {
		if r.Account == shared.Account {
			continue
		}
		if Get(r, 21041) == city || Get(r, 25041) == city || Get(r, 22041) == city || Get(r, 26041) == city {
			return nil, Deny("city has residents or relocation")
		}
		moves, er := readPrivate[map[int64]*WarMovement](r, "war:movement")
		if er != nil {
			return nil, er
		}
		for _, m := range moves {
			if m != nil && m.State != 0 && (m.Start == city || m.Target == city) {
				return nil, Deny("city has active troops")
			}
		}
		assaults, er := readWarAssaults(r)
		if er != nil {
			return nil, er
		}
		for _, a := range assaults {
			if !a.Finished && a.Round == c.Round && a.City == city {
				return nil, Deny("city under siege")
			}
		}
	}
	owners, err := WarTerritoryOwners(shared, c.Round)
	if err != nil {
		return nil, err
	}
	for _, member := range g.Members {
		r := roles[member.Account]
		if r == nil {
			return nil, ErrUnionParticipants
		}
		if err = e.WarCityProductionSync(shared, r, owners); err != nil {
			return nil, err
		}
	}
	w, err = readWarTerritory(shared)
	if err != nil {
		return nil, err
	}
	if err = warSetCityOwner(w.Cities[city], 0, now); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "war:territory", w); err != nil {
		return nil, err
	}
	delete(owners, city)
	for _, member := range g.Members {
		if err = e.WarCityProductionSync(shared, roles[member.Account], owners); err != nil {
			return nil, err
		}
	}
	if err = e.WarOfficialSync(shared, actor, roles); err != nil {
		return nil, err
	}
	return true, nil
}
