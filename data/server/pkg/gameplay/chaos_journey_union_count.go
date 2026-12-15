package gameplay

import "shiguang/pkg/storage"

// Counts only current members with a live display lease; never scans role payloads.
func (e *Engine) ChaosJourneyUnionRegionCount(world, index, actor *storage.Role, activity int64) (any, error) {
	if activity != 818 || Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos region count unavailable")
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	guild := unions.ForRole(actor.ID)
	if guild == nil || guild.Members[actor.ID].Account != actor.Account {
		return nil, Deny("chaos union membership required")
	}
	book, err := readPrivate[*ChaosJourneyPresence](index, chaosJourneyPresenceKey)
	if err != nil {
		return nil, err
	}
	counts := [7]int64{}
	p, _, _ := e.activityPeriod()
	if book != nil && book.Period == p {
		for id, r := range book.Players {
			if _, ok := guild.Members[id]; ok && r.Region >= 1 && r.Region <= 7 && r.Seen+ChaosJourneyPresenceLease > e.Sec() {
				counts[r.Region-1]++
			}
		}
	}
	rows := []any{}
	for i, n := range counts {
		rows = append(rows, map[string]any{"regionId": int64(i + 1), "count": n})
	}
	return rows, nil
}
