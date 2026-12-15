package gameplay

import "shiguang/pkg/storage"

type ChaosHelpPush struct {
	Engine                  *Engine
	World                   string
	Period, Owner, Discover int64
}

func (e *Engine) ChaosHelpNotice(world string, owner *storage.Role, shared *storage.Role) *ChaosHelpPush {
	b, err := e.chaosHelpBook(shared)
	if err != nil || b.Records[owner.ID] == nil {
		return nil
	}
	r := b.Records[owner.ID]
	return &ChaosHelpPush{e, world, b.Period, owner.ID, r.Discovered}
}
func (p *ChaosHelpPush) ForRole(shared, actor *storage.Role) (any, error) {
	if actor.ID != p.Owner {
		return nil, nil
	}
	b, err := p.Engine.chaosHelpBook(shared)
	if err != nil {
		return nil, err
	}
	r := b.Records[actor.ID]
	if b.Period != p.Period || r == nil || r.Discovered != p.Discover || r.Account != actor.Account {
		return nil, nil
	}
	id, err := p.Engine.chaosHelpMember(shared, actor)
	if err != nil {
		if IsRefusal(err) {
			return nil, nil
		}
		return nil, err
	}
	if id != r.Union {
		return nil, nil
	}
	s, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	if s == nil || s.Period != p.Period {
		return nil, nil
	}
	if s.Event != nil && s.Event.Discovered != p.Discover {
		return nil, nil
	}
	return map[string]any{"discoverTime": p.Discover, "curEvent": s.Event}, nil
}
