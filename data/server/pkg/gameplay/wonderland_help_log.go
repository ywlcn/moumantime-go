package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Active guardians plus this caller's new, unclaimed finder rewards are listed.
// Claimed and historical deaths are omitted: checkAllPveGet ignores rewardFlag.
func (e *Engine) WonderlandHelpLog(world, actor *storage.Role, activity int64) (any, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != period {
		return nil, Deny("wonderland not entered")
	}
	if _, err = e.WonderlandFoundation(world, actor, "getUserData", activity); err != nil {
		return nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	g := book.Groups[u.Group]
	guardians := wonderGuardians(g, wonderFloorID(u))
	ids := []int64{}
	for id, guard := range guardians {
		if guard != nil && (guard.Damage < guard.HP || guard.FinderReward != nil && !guard.FinderReward.Claimed && guard.FinderReward.Player == actor.ID && guard.FinderReward.Account == actor.Account) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rows := []any{}
	for _, id := range ids {
		guard := guardians[id]
		event := guard.event().(map[string]any)
		monster := event["monster"].(map[string]any)
		monster["blood"] = guard.HP - guard.Damage
		monster["dead"] = guard.Damage >= guard.HP
		event["createTime"] = guard.Created * 1000
		event["winUser"] = guard.Killer
		event["rewardFlag"] = false
		rows = append(rows, event)
	}
	return map[string]any{"eventData": rows}, nil
}
