package gameplay

import (
	"shiguang/pkg/storage"
)

const skyBattleFinalRoomKey = "sky-battle:final-rooms:v1"

func (e *Engine) skyBattleFinalActive() bool { return e.skyBattleSchedule() >= 4 }
func (e *Engine) skyBattleSessionID() int64 {
	if e.skyBattleFinalActive() {
		return 5
	}
	return 3
}
func (e *Engine) skyBattleStateKey(key string) string {
	if e.skyBattleFinalActive() {
		if key == skyBattleRoomKey {
			return skyBattleFinalRoomKey
		}
		return key + ":final"
	}
	return key
}
func (e *Engine) skyBattleFightBegin() int64 {
	p, _, _ := e.activityPeriod()
	if e.skyBattleFinalActive() {
		return p + 4*86400 + 3600
	}
	return p + 2*86400
}
func (e *Engine) skyBattleFightWindow() bool {
	return e.skyBattleSchedule() == 3 || e.skyBattleSchedule() == 4 && e.Sec() >= e.skyBattleFightBegin()
}
func (e *Engine) skyBattleFinalRooms(world *storage.Role) (*SkyBattleRoomBook, error) {
	q, err := e.skyBattleQualification(world)
	if err != nil {
		return nil, err
	}
	v, err := readPrivate[*SkyBattleRoomBook](world, skyBattleFinalRoomKey)
	if err != nil {
		return nil, err
	}
	if v != nil && v.Period == q.Period {
		return v, nil
	}
	v = &SkyBattleRoomBook{Period: q.Period, Rooms: []SkyBattleRoom{q.FinalRoom}}
	if err = writePrivate(world, skyBattleFinalRoomKey, v); err != nil {
		return nil, err
	}
	return v, nil
}
