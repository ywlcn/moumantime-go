package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) RocketExploreNeedsRoster(world *storage.Role) (bool, error) {
	u, err := e.rocketUniverse(world)
	_, end, _, _ := e.RocketWindow()
	return !u.Frozen && e.Sec() >= end, err
}
func (e *Engine) RocketExploreInviteAccounts(world *storage.Role) ([]string, error) {
	u, err := e.rocketUniverse(world)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for account, until := range u.Presence {
		if until > e.Sec() {
			out = append(out, account)
		}
	}
	sort.Strings(out)
	return out, nil
}
