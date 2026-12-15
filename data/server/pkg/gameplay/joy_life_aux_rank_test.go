package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
)

func TestJoyLifeAuxNativeRankCommittedCamp(t *testing.T) {
	e := ployTestEngine(t)
	actor := &storage.Role{ID: 5, Account: "aux-rank", Attributes: map[string]any{}}
	actor.Set(1061, 1)
	actor.Set(Key(2004, 5150), 1)
	world := &storage.Role{ID: 99, Account: "world", Attributes: map[string]any{}}
	empty, err := e.JoyLifeAuxRank(world, actor, 1202, 0)
	if err != nil || empty.RankMsg.RankList != `{"rankInfo":[],"rankTemp":[]}` {
		t.Fatal(empty, err)
	}
	start, _, _ := e.activityPeriod()
	if err = writePrivate(actor, joyLifeStateKey, &JoyLifePractice{Period: start, SectID: 2}); err != nil {
		t.Fatal(err)
	}
	book := &JoyLifePVPBook{Period: start, Rounds: map[int64]*JoyLifePVPRound{1: {CampScore: map[int64]int64{1: 10, 2: 30}}, 2: {CampScore: map[int64]int64{1: 5, 2: 15}}}}
	if err = writePrivate(world, joyPVPKey(1), book); err != nil {
		t.Fatal(err)
	}
	out, err := e.JoyLifeAuxRank(world, actor, 1205, 0)
	if err != nil || out.RankMsg.MyRank != 1 || out.RankMsg.MyValue != "45" {
		t.Fatal(out, err)
	}
	var payload struct {
		RankInfo []map[string]any `json:"rankInfo"`
	}
	if err = json.Unmarshal([]byte(out.RankMsg.RankList), &payload); err != nil || len(payload.RankInfo) != 2 || payload.RankInfo[0]["teamId"] != float64(2) {
		t.Fatal(payload, err)
	}
	actor.Set(1061, 2)
	out, err = e.JoyLifeAuxRank(world, actor, 1205, 0)
	if err != nil || out.RankMsg.MyRank != 0 {
		t.Fatal("cross-server score", err)
	}
	for _, pair := range [][2]int64{{1205, 1}, {1204, 0}} {
		if _, err = e.JoyLifeAuxRank(world, actor, pair[0], pair[1]); !IsRefusal(err) {
			t.Fatal("invalid partition", pair)
		}
	}
}
