package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const chaosJourneyPresenceKey = "chaos-journey:presence:v1"
const ChaosJourneyPresenceLimit = 256
const ChaosJourneyPresenceLease = 15 * 60

type ChaosJourneyPresence struct {
	Period  int64
	Players map[int64]ChaosJourneyPresencePlayer
}
type ChaosJourneyPresencePlayer struct {
	Region, Union, Seen, Server int64
	Account                     string
}

// A bounded display lease, not authority for combat or rewards. Refresh and
// business changes must commit in the same transaction, including capacity refusal.
func (e *Engine) ChaosJourneyProjectPresence(index, actor *storage.Role, out any) error {
	v, ok := out.(map[string]any)
	if !ok {
		return nil
	}
	info, ok := v["playerInfo"].(map[string]any)
	if !ok {
		return nil
	}
	own, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return err
	}
	p, _, _ := e.activityPeriod()
	now := e.Sec()
	book, err := readPrivate[*ChaosJourneyPresence](index, chaosJourneyPresenceKey)
	if err != nil {
		return err
	}
	if book == nil || book.Period != p {
		book = &ChaosJourneyPresence{Period: p, Players: map[int64]ChaosJourneyPresencePlayer{}}
	}
	if book.Players == nil {
		book.Players = map[int64]ChaosJourneyPresencePlayer{}
	}
	for id, r := range book.Players {
		if r.Region < 1 || r.Region > 7 || r.Seen+ChaosJourneyPresenceLease <= now {
			delete(book.Players, id)
		}
	}
	delete(book.Players, actor.ID)
	players := []any{}
	if own != nil && own.Period == p && own.Entered {
		ids := []int64{}
		for id, r := range book.Players {
			if r.Region == own.Region {
				ids = append(ids, id)
			}
		}
		if len(ids) >= ChaosJourneyPresenceLimit {
			return Deny("chaos region presence capacity reached")
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		union := Get(actor, 1052)
		for _, id := range ids {
			r := book.Players[id]
			players = append(players, map[string]any{"playerId": id, "sameUnion": union > 0 && union == r.Union})
		}
		book.Players[actor.ID] = ChaosJourneyPresencePlayer{Region: own.Region, Union: union, Seen: now, Server: Get(actor, 1061), Account: actor.Account}
	}
	info["regionPlayers"] = players
	return writePrivate(index, chaosJourneyPresenceKey, book)
}
