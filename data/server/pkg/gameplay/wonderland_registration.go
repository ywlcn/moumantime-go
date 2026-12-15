package gameplay

import (
	"shiguang/pkg/storage"
)

const wonderRegistrationKey = "wonderland:registration:v1"
const wonderRegistrationObserveKey = "wonderland:registration-observe:v1"

type WonderlandRegistration struct {
	Period, CapturedAt int64
	Unions             *UnionRegistry
}

// UnionCommand calls this before changing any membership. Lazy capture is exact
// only for periods observed by this version; legacy entered worlds stay legacy.
func (e *Engine) freezeWonderlandRegistration(world *storage.Role) error {
	p, _, show := e.activityPeriod()
	if e.Sec() < p+86400-900 || e.Sec() >= show {
		return nil
	}
	observed, err := readPrivate[int64](world, wonderRegistrationObserveKey)
	if err != nil {
		return err
	}
	if observed != p {
		return nil
	}
	old, err := readPrivate[*WonderlandRegistration](world, wonderRegistrationKey)
	if err != nil {
		return err
	}
	if old != nil && old.Period == p {
		return nil
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return err
	}
	if book != nil && book.Period == p && len(book.Groups) > 0 {
		return nil
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return err
	}
	// Copy only public guild identity and real member identity/job, never mutable
	// gameplay data. This registry is registration, not activity participation.
	frozen := &UnionRegistry{Guilds: map[int64]*UnionData{}}
	seen := map[int64]bool{}
	for id, g := range unions.Guilds {
		if g == nil || g.ID != id || id <= 0 {
			return Deny("invalid registration guild")
		}
		copy := &UnionData{ID: g.ID, Level: g.Level, Exp: g.Exp, Flag: g.Flag, Leader: g.Leader, Name: g.Name, Members: map[int64]UnionMember{}}
		for player, m := range g.Members {
			if player <= 0 || m.ID != player || m.Account == "" || m.Account == world.Account || seen[player] {
				return Deny("invalid registration member")
			}
			seen[player] = true
			copy.Members[player] = m
		}
		frozen.Guilds[id] = copy
	}
	return writePrivate(world, wonderRegistrationKey, &WonderlandRegistration{Period: p, CapturedAt: e.Sec(), Unions: frozen})
}
func readWonderlandUnions(world *storage.Role, period int64) (*UnionRegistry, error) {
	frozen, err := readPrivate[*WonderlandRegistration](world, wonderRegistrationKey)
	if err != nil {
		return nil, err
	}
	if frozen != nil && frozen.Period == period {
		if frozen.Unions == nil || frozen.Unions.Guilds == nil {
			return nil, Deny("invalid wonderland registration")
		}
		return frozen.Unions, nil
	}
	return ReadUnions(world)
}
func (e *Engine) wonderlandUnions(world *storage.Role) (*UnionRegistry, error) {
	p, _, _ := e.activityPeriod()
	if e.Sec() >= p && e.Sec() < p+86400-900 {
		if err := writePrivate(world, wonderRegistrationObserveKey, p); err != nil {
			return nil, err
		}
	}
	if err := e.freezeWonderlandRegistration(world); err != nil {
		return nil, err
	}
	return readWonderlandUnions(world, p)
}
