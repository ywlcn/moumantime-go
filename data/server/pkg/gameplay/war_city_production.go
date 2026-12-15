package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type WarCityOwnership struct{ At, Owner int64 }

func warSetCityOwner(c *WarCityBattle, owner, at int64) error {
	if owner < 0 || at <= 0 {
		return Deny("invalid territory ownership event")
	}
	if len(c.Ownership) == 0 && c.Owner != 0 {
		initialAt := c.OccupiedAt
		if initialAt <= 0 {
			initialAt = at
		}
		c.Ownership = append(c.Ownership, WarCityOwnership{At: initialAt, Owner: c.Owner})
	}
	if c.Owner == owner {
		return nil
	}
	if len(c.Ownership) > 0 && at < c.Ownership[len(c.Ownership)-1].At {
		return Deny("ownership event precedes durable history")
	}
	c.Ownership = append(c.Ownership, WarCityOwnership{At: at, Owner: owner})
	c.Owner = owner
	c.OccupiedAt = at
	return nil
}

// Shared transaction hook for future authorized city-loss/capture producers.
func (e *Engine) WarRecordCityOwnership(shared *storage.Role, city, owner int64) error {
	world, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	c := world.Cities[city]
	if c == nil {
		return Deny("unknown durable territory")
	}
	if err = warSetCityOwner(c, owner, e.Sec()); err != nil {
		return err
	}
	return writePrivate(shared, "war:territory", world)
}

type WarCityProduction struct {
	Round, UnionID, Item, Rate, Anchor, RoundEnd, Pending, Joined, LastSeen int64
	Version                                                                 int
	Active                                                                  bool
}

func (e *Engine) closeCityProduction(p *WarCityProduction, at int64) {
	if !p.Active {
		return
	}
	until := min(e.Sec(), min(at, p.RoundEnd))
	cap := e.Config.Constants.N("WAR_SETTLE_LIMIT_DURATION")
	p.Pending += max(int64(0), min(until-p.Anchor, cap)) / 60 * p.Rate
	p.Anchor = until
	p.Active = false
}
func (e *Engine) WarCityProductionSync(shared, r *storage.Role, owners map[int64]int64) error {
	all, err := readPrivate[map[int64]*WarCityProduction](r, "war:city-production")
	if err != nil {
		return err
	}
	if all == nil {
		all = map[int64]*WarCityProduction{}
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(r.ID)
	if g == nil {
		return Deny("actual union membership required")
	}
	world, err := readWarTerritory(shared)
	if err != nil {
		return err
	}
	joined := g.Members[r.ID].Joined
	legacyChanged := false
	if e.Config.Constants.N("WAR_SETTLE_LIMIT_DURATION") <= 0 {
		return Deny("city production cap missing")
	}
	for _, row := range e.Config.Tables["WarCity"] {
		city := row.N("tid")
		c := world.Cities[city]
		current := c != nil && c.Round == Get(r, 63041) && row.N("map") == Get(r, 71041)
		owned := current && c.Owner == g.ID
		if owned || Get(r, Key(38041, city)) != 0 {
			r.Set(Key(38041, city), owned)
		}
		p := all[city]
		if c != nil && len(c.Ownership) == 0 && c.Owner != 0 {
			anchor := c.OccupiedAt
			if anchor <= 0 {
				anchor = e.Sec()
			}
			c.Ownership = []WarCityOwnership{{At: anchor, Owner: c.Owner}}
			legacyChanged = true
		}
		if c != nil && len(c.Ownership) > 0 && c.Ownership[len(c.Ownership)-1].Owner != c.Owner {
			return Deny("territory owner changed without history")
		}
		if p != nil && (p.UnionID != g.ID || p.Joined != joined) {
			e.closeCityProduction(p, p.LastSeen)
			p.UnionID = g.ID
			p.Joined = joined
			p.Version = 0
		}
		if p != nil && p.Round != Get(r, 63041) {
			old := c
			if old == nil || old.Round != p.Round {
				old = world.Archive[p.Round][city]
			}
			if old == nil {
				return Deny("prior round ownership history unavailable")
			}
			e.advanceCityProduction(p, old, g.ID, joined)
			e.closeCityProduction(p, p.RoundEnd)
		}
		item, rate := row.N("item"), row.N("inc")
		if Get(r, 62041) != 0 {
			item, rate = row.N("mess_item"), row.N("mess_inc")
		}
		if current && item > 0 && rate > 0 && (p == nil || p.Round != c.Round) {
			pending := int64(0)
			if p != nil {
				pending = p.Pending
				if pending > 0 && p.Item != item {
					return Deny("unclaimed city item changed")
				}
			}
			p = &WarCityProduction{Round: c.Round, UnionID: g.ID, Item: item, Rate: rate, RoundEnd: Get(r, 39041), Pending: pending, Joined: joined}
			all[city] = p
			if joined <= 0 {
				p.Version = len(c.Ownership)
				p.Active = owned
				p.Anchor = e.Sec()
			}
		}
		if p == nil {
			continue
		}
		if c != nil && p.Round == c.Round {
			e.advanceCityProduction(p, c, g.ID, joined)
		}
		if !current {
			e.closeCityProduction(p, p.RoundEnd)
		}
		if p.Active {
			p.LastSeen = e.Sec()
		}
		r.Set(Key(72041, city), p.Anchor)
		r.Set(Key(73041, city), p.Pending)
	}
	if legacyChanged {
		if err = writePrivate(shared, "war:territory", world); err != nil {
			return err
		}
	}
	return writePrivate(r, "war:city-production", all)
}
func (e *Engine) WarSettleBuild(shared, r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	all, err := readPrivate[map[int64]*WarCityProduction](r, "war:city-production")
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for id := range all {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	award := NewAward()
	total := int64(0)
	cap := e.Config.Constants.N("WAR_SETTLE_LIMIT_DURATION")
	for _, id := range ids {
		p := all[id]
		count := p.Pending
		if p.Active {
			elapsed := max(int64(0), min(min(e.Sec(), p.RoundEnd)-p.Anchor, cap))
			count += elapsed / 60 * p.Rate
			p.Anchor = min(e.Sec(), p.RoundEnd) - elapsed%60
			if elapsed == cap {
				p.Anchor = min(e.Sec(), p.RoundEnd)
			}
		}
		if count > 0 {
			if err = e.Grant(r, award, p.Item, count); err != nil {
				return nil, err
			}
			total += count
			p.Pending = 0
		}
		r.Set(Key(72041, id), p.Anchor)
		r.Set(Key(73041, id), p.Pending)
	}
	if total == 0 {
		return nil, Deny("no city production available")
	}
	r.Set(1041, e.Sec())
	if err = writePrivate(r, "war:city-production", all); err != nil {
		return nil, err
	}
	return award, nil
}

func (e *Engine) advanceCityProduction(p *WarCityProduction, c *WarCityBattle, unionID, joined int64) {
	for p.Version < len(c.Ownership) {
		ev := c.Ownership[p.Version]
		if ev.At > e.Sec() {
			break
		}
		e.closeCityProduction(p, ev.At)
		if ev.Owner == unionID {
			p.Active = true
			p.Anchor = max(ev.At, joined)
			if joined <= 0 {
				p.Anchor = max(p.Anchor, p.LastSeen)
			}
		}
		p.Version++
	}
}
