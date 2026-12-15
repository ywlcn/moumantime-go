package gameplay

import (
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"testing"
)

func TestMusterArmyNativeProgressZeroes(t *testing.T) {
	q := musterQuest{ID: 101, Status: 1, Progress: musterProgress(map[int64]int64{2: 7})}
	encoded, err := msgpack.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	var decoded musterQuest
	if err = msgpack.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	for id := int64(1); id <= 12; id++ {
		n, ok := decoded.Progress[id]
		want := int64(0)
		if id == 2 {
			want = 7
		}
		if !ok || n != want {
			t.Fatalf("native progress %d=%d exists=%v", id, n, ok)
		}
	}
}

func TestMusterArmyNativeResourceEra(t *testing.T) {
	detail := map[string]any{"detailConfig": map[string]any{"commonConfig": map[string]any{"conditionConfig": []any{}, "mallConfig": []any{}}}}
	decorateMusterArmy(ActivityDefinition{ID: MusterArmyActivityID}, detail)
	var cfg struct {
		Levels []struct {
			Age   int64 `json:"age"`
			Spine int64 `json:"soldierspine"`
		} `json:"levels"`
	}
	if err := json.Unmarshal([]byte(detail["detailConfig"].(map[string]any)["uniqueConfig"].(string)), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Levels) != 10 {
		t.Fatal("missing local progression levels")
	}
	for _, level := range cfg.Levels {
		if level.Age != 4 || level.Spine != 4 {
			t.Fatalf("unavailable native soldier era: %+v", level)
		}
	}
}
