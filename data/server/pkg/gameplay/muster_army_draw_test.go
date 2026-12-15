package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"strings"
	"testing"
	"time"
)

func TestMusterArmyAwardFigureContract(t *testing.T) {
	detail := map[string]any{"detailConfig": map[string]any{"commonConfig": map[string]any{"conditionConfig": []any{}, "mallConfig": []any{}}}}
	decorateMusterArmy(ActivityDefinition{ID: 843}, detail)
	raw := detail["detailConfig"].(map[string]any)["uniqueConfig"].(string)
	var cfg struct {
		Draws []struct {
			ID     int64  `json:"id"`
			Reward string `json:"reward"`
			Figure string `json:"figure"`
		} `json:"draws"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Draws) == 0 {
		t.Fatal("empty draw configuration")
	}
	for _, d := range cfg.Draws {
		choices, figures := strings.Split(d.Reward, ";"), strings.Split(d.Figure, ";")
		if len(choices) != len(figures) {
			t.Fatal("optional figure/reward mismatch", d.ID)
		}
		for _, figure := range figures {
			if figure != "0|1" {
				t.Fatal("invalid item-only figure", figure)
			}
		}
	}
	if p := os.Getenv("MUSTER_DRAW_FIXTURE"); p != "" {
		if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMusterArmyDrawPoolPersistence(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 99183, Account: "muster-pool", Attributes: map[string]any{}}
	r.Set(Key(2004, 5022), 1)
	if _, err := e.MusterArmy(r, "enter", nil, nil); err != nil {
		t.Fatal(err)
	}
	for choice := int64(0); choice < int64(len(activityRewardPools["muster.choice"])); choice++ {
		if _, err := e.MusterArmy(r, "drawoptional", nil, map[int64]int64{1: choice}); err != nil {
			t.Fatal(err)
		}
		st, _ := e.musterState(r, false)
		st.DrawMisses = musterDrawCatalog.Guarantee - 1
		if err := e.saveMuster(r, st); err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(r)
		var reload storage.Role
		if err := json.Unmarshal(encoded, &reload); err != nil {
			t.Fatal(err)
		}
		r = &reload
		prize, _ := activityPoolPrize("muster.choice", choice)
		before := Get(r, Key(13005, prize.Item))
		r.Set(Key(13005, 135003), 1)
		result, err := e.MusterArmy(r, "draw", map[string]int64{"count": 1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ids := result.(map[string]any)["drawIdList"].([]int64)
		if len(ids) != 1 || ids[0] != 1 || Get(r, Key(13005, prize.Item)) != before+prize.Count || Get(r, 4149) != 0 {
			t.Fatal("guaranteed selected award not persisted", choice, result)
		}
	}
	before := map[int64]int64{}
	for _, row := range musterDrawCatalog.Rows {
		if row.Item > 0 {
			before[row.Item] = Get(r, Key(13005, row.Item))
		}
	}
	prize, _ := activityPoolPrize("muster.choice", 5)
	before[prize.Item] = Get(r, Key(13005, prize.Item))
	r.Set(Key(13005, 135003), 10)
	result, err := e.MusterArmy(r, "draw", map[string]int64{"count": 10}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ids := result.(map[string]any)["drawIdList"].([]int64)
	expected := map[int64]int64{}
	for _, id := range ids {
		found := false
		for _, row := range musterDrawCatalog.Rows {
			if row.ID == id {
				found = true
				if row.Pool != "" {
					expected[prize.Item] += prize.Count
				} else {
					expected[row.Item] += row.Count
				}
			}
		}
		if !found {
			t.Fatal("unknown draw result", id)
		}
	}
	if len(ids) != 10 || Get(r, Key(13005, 135003)) != 0 {
		t.Fatal("wrong draw cost/count")
	}
	for item, amount := range expected {
		if Get(r, Key(13005, item)) != before[item]+amount {
			t.Fatal("drawIdList does not match actual grant", item)
		}
	}
}
