package gameplay

import "shiguang/pkg/storage"

// Version 1 is generated only at a new successful guardian death. No history is inferred.
type WonderlandFinderReward struct {
	Version, Player, Server, Amount, Created int64
	Account                                  string
	Claimed                                  bool
}

func (e *Engine) WonderlandHelpReceive(world, actor *storage.Role, activity, island int64, pos WonderlandPosition, all bool) (any, error) {
	if _, err := e.WonderlandIslandList(world, actor, activity); err != nil {
		return nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	g := book.Groups[u.Group]
	selected := []*WonderlandGuardian{}
	for _, guard := range wonderGuardians(g, wonderFloorID(u)) {
		if guard == nil {
			continue
		}
		if !all && (guard.Island != island || guard.Position != pos) {
			continue
		}
		r := guard.FinderReward
		if r == nil || r.Claimed || r.Player != actor.ID || r.Account != actor.Account {
			continue
		}
		if r.Version != 1 || r.Server != Get(actor, 1061) || r.Server != g.Server || r.Amount != 1 || r.Created <= 0 || guard.Finder != actor.ID || guard.HP <= 0 || guard.Damage != guard.HP || guard.Killer <= 0 {
			return nil, Deny("invalid wonderland finder reward")
		}
		selected = append(selected, guard)
	}
	if len(selected) == 0 || len(selected) > 3 || !all && len(selected) != 1 {
		return nil, Deny("no pending wonderland finder reward")
	}
	award := NewAward()
	for _, guard := range selected {
		if err = e.Grant(actor, award, 101000, guard.FinderReward.Amount); err != nil {
			return nil, err
		}
		guard.FinderReward.Claimed = true
	}
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return nil, err
	}
	return map[string]any{"rewardData": map[string]any{"reward": award, "score": int64(0), "keyNum": int64(0)}}, nil
}
