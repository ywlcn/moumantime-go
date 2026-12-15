package gameplay

import (
	"encoding/json"
	"testing"
)

func TestRocketResultFiltersLegacySeatsWithoutMutatingRecord(t *testing.T) {
	original := map[string]any{"seats": []rocketMakeSeat{{SeatIndex: 0}, {SeatIndex: 1, PlayerID: 7, GiantID: 102001}, {SeatIndex: 2, NPC: true, GiantID: 102002}, {SeatIndex: 3}}, "berthCount": 4, "memberCount": 2, "myAward": map[string]any{"ids": []int64{18200113005}, "counts": []int64{1}}}
	b, _ := json.Marshal(original)
	var legacy map[string]any
	if err := json.Unmarshal(b, &legacy); err != nil {
		t.Fatal(err)
	}
	for _, source := range []map[string]any{original, legacy} {
		before, _ := json.Marshal(source)
		out, err := rocketMakeResultView(source)
		if err != nil {
			t.Fatal(err)
		}
		seats := out["seats"].([]rocketMakeSeat)
		if len(seats) != 2 || seats[0].SeatIndex != 1 || seats[0].PlayerID != 7 || !seats[1].NPC || seats[1].SeatIndex != 2 {
			t.Fatal("lost actual passenger/NPC or padded result", seats)
		}
		after, _ := json.Marshal(source)
		if string(before) != string(after) {
			t.Fatal("reading legacy record mutated source")
		}
		awardBefore, _ := json.Marshal(source["myAward"])
		awardAfter, _ := json.Marshal(out["myAward"])
		if string(awardBefore) != string(awardAfter) {
			t.Fatal("result changed rewards")
		}
	}
}
