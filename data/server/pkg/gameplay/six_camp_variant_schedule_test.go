package gameplay

import (
	"bytes"
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampVariantScheduleReadOnly(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 25, 4, 0, 0, 0, time.UTC) }}
	actor := &storage.Role{ID: 1, Account: "schedule", Attributes: map[string]any{}}
	world := &storage.Role{ID: 2, Account: "schedule-world", Attributes: map[string]any{}}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{
		10: {ID: 10, Members: map[int64]UnionMember{1: {ID: 1}}},
		11: {ID: 11, Members: map[int64]UnionMember{}},
	}}
	if err := writePrivate(world, "unions", u); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{859, 860, 861} {
		if _, err := e.SixCampVariantFloorCounts(world, actor, id); !IsRefusal(err) {
			t.Fatal("locked preview accepted", err)
		}
		profile, _ := SixCampVariant(id)
		actor.Set(Key(2004, profile.Module), 1)
		before, _ := json.Marshal([]*storage.Role{actor, world})
		counts, err := e.SixCampVariantFloorCounts(world, actor, id)
		if err != nil {
			t.Fatal(err)
		}
		rows := counts.(map[string]any)["floorNumInfoList"].([]any)
		for i, raw := range rows {
			row := gameconfig.Row(raw.(map[string]any))
			want := int64(0)
			if i == 0 {
				want = 1
			}
			if row.N("floor") != int64(10000+i) || row.N("unionNum") != want {
				t.Fatal("fabricated floor members", row)
			}
		}
		detail, err := e.SixCampVariantDetail(actor, id)
		if err != nil {
			t.Fatal(err)
		}
		var unique struct {
			Promote []struct {
				RankID int64  `json:"rankId"`
				Up     int64  `json:"up"`
				Score  string `json:"score"`
				Reward string `json:"reward"`
			} `json:"sixCampPromoteConfigs"`
		}
		if err := json.Unmarshal([]byte(detail.(map[string]any)["detailConfig"].(map[string]any)["uniqueConfig"].(string)), &unique); err != nil {
			t.Fatal(err)
		}
		if len(unique.Promote) != 3 {
			t.Fatal("native schedule requires three floor rows")
		}
		for i, row := range unique.Promote {
			wantReward := ""
			if i == 0 {
				wantReward = sixCampCatalogRewards(sixCampCatalog.VariantEntryRewards)
			}
			if row.RankID != int64(10000+i) || row.Up != 0 || row.Reward != wantReward || row.Score != "1;0|2;0|3;0|4;0|5;0|6;0" {
				t.Fatal("unsupported promotion or reward", row)
			}
		}
		after, _ := json.Marshal([]*storage.Role{actor, world})
		if !bytes.Equal(before, after) {
			t.Fatal("schedule preview mutated role/world")
		}
	}
}
