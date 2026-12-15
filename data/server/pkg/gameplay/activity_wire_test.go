package gameplay

import (
	"github.com/vmihailenco/msgpack/v5"
	"testing"
)

// Verify exact client field names through the production encoder, not only Go calls.
func TestActivityWireNames(t *testing.T) {
	for _, tc := range []struct {
		value any
		keys  []string
	}{
		{PVPMatch{}, []string{"roleId", "rank", "score", "fp"}},
		{PVPRecord{}, []string{"roleId1", "roleId2", "win", "result"}},
		{worldPeriod{}, []string{"id", "startTime", "endTime", "armyType"}},
		{HorseMatch{}, []string{"matchId", "players", "horses", "roundIndex", "result"}},
		{HorseRunner{}, []string{"playerId", "typeTid", "baseSpeed", "events", "releaseSkillLog"}},
		{HorsePlayer{}, []string{"playerId", "assignedHorses", "initHorseSlot"}},
		{HorseRank{}, []string{"playerId", "horseTypeTid", "ranking", "startTime", "finishTime"}},
		{bowlNotice{}, []string{"playerId", "itemId", "count", "time", "gear"}},
	} {
		b, err := msgpack.Marshal(tc.value)
		if err != nil {
			t.Fatal(err)
		}
		var obj map[string]any
		if err = msgpack.Unmarshal(b, &obj); err != nil {
			t.Fatal(err)
		}
		for _, key := range tc.keys {
			if _, ok := obj[key]; !ok {
				t.Errorf("%T missing wire key %s: %v", tc.value, key, obj)
			}
		}
	}
}
