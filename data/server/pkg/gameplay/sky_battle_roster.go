package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// A stable local edition index; no claim about the original server season ID.
func skyBattleEdition(period int64) int64 { return period/604800 + 1 }

func (e *Engine) SkyBattleRoster(world, actor *storage.Role, activity, rosterID int64) (any, error) {
	if activity != 805 || Get(actor, Key(2004, 8029)) == 0 || rosterID < 0 {
		return nil, Deny("sky roster unavailable")
	}
	if e.skyBattleFinalFinished() {
		// No registered points room means this period has no real champion.
		p, _, _ := e.activityPeriod()
		book, err := readPrivate[*SkyBattleRoomBook](world, skyBattleRoomKey)
		if err != nil {
			return nil, err
		}
		if book != nil && book.Period == p && len(book.Rooms) > 0 {
			if _, err = e.skyBattleFinalFreeze(world); err != nil {
				return nil, err
			}
		}
	}
	archive, err := readPrivate[[]SkyBattleChampion](world, skyBattleChampionsKey)
	if err != nil {
		return nil, err
	}
	sort.Slice(archive, func(i, j int) bool { return archive[i].Period < archive[j].Period })
	rows := []any{}
	for _, entry := range archive {
		id := skyBattleEdition(entry.Period)
		if rosterID != 0 && id != rosterID {
			continue
		}
		members := []any{}
		for i, m := range entry.Team.Members {
			members = append(members, map[string]any{"playerId": m.PlayerID, "position": int64(i + 1)})
		}
		if len(members) == 0 {
			continue
		}
		zone := map[string]any{"zoneId": int64(1), "teamId": entry.Team.ID, "teamName": entry.Team.Name, "captainId": entry.Team.Captain, "members": members}
		rows = append(rows, map[string]any{"rosterId": id, "zoneList": []any{zone}})
	}
	if rosterID > 0 && len(rows) == 0 {
		return nil, Deny("sky roster edition missing")
	}
	return map[string]any{"sessionList": rows}, nil
}

func (e *Engine) SkyBattleWorshipProject(actor *storage.Role) error {
	day, err := readPrivate[int64](actor, "sky-battle:worship-day")
	if err != nil {
		return err
	}
	actor.Set(2329, day == (e.Sec()+8*3600)/86400)
	return nil
}

func (e *Engine) SkyBattleWorship(world, actor *storage.Role, activity int64) (any, error) {
	if activity != 805 || Get(actor, Key(2004, 8029)) == 0 || !e.skyBattleFinalFinished() {
		return nil, Deny("sky worship unavailable")
	}
	frozen, err := e.skyBattleFinalFreeze(world)
	if err != nil {
		return nil, err
	}
	if len(frozen.Rooms) == 0 || len(frozen.Rooms[0].Teams) == 0 || len(frozen.Rooms[0].Teams[0].Team.Members) == 0 {
		return nil, Deny("sky champion unavailable")
	}
	day := (e.Sec() + 8*3600) / 86400
	old, err := readPrivate[int64](actor, "sky-battle:worship-day")
	if err != nil {
		return nil, err
	}
	if old == day {
		return nil, Deny("sky worship already claimed today")
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, specialFixedReward("Worship")); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "sky-battle:worship-day", day); err != nil {
		return nil, err
	}
	if err = e.SkyBattleWorshipProject(actor); err != nil {
		return nil, err
	}
	return map[string]any{"reward": specialFixedRewardString("Worship"), "awardData": award}, nil
}
