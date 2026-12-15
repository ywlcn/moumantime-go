package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestFiveHillCatalogSkinBindingsAndActualRewards(t *testing.T) {
	e := ployTestEngine(t)
	known := map[int64]bool{}
	for _, skin := range e.Config.Tables["MateSkin"] {
		if skin.N("need_item") > 0 {
			known[skin.N("need_item")] = true
		}
	}
	actor := func(id int64) *storage.Role {
		r := &storage.Role{ID: id, Account: "five-hill-catalog", Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5037), 1)
		return r
	}
	r := actor(86301)
	d, err := e.genericDefinition(r, 863)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := e.GenericActivityDetail(r, 863)
	if err != nil {
		t.Fatal(err)
	}
	skinMalls := map[int64]bool{}
	for _, raw := range detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		if row["param"] == "5|0|0|0" {
			o, err := offer(d, row["id"].(int64))
			if err != nil || len(o.Rewards) != 1 || len(o.Rewards[0]) != 1 || !known[o.Rewards[0][0].Item] {
				t.Fatal("non-skin classified as native skin", row)
			}
			skinMalls[o.ID] = true
		}
	}
	if len(skinMalls) != len(fiveHillCatalog.SkinBindings) {
		t.Fatal("skin binding coverage")
	}
	for _, binding := range fiveHillCatalog.SkinBindings {
		if !known[binding.Skin] || !skinMalls[binding.Mall] {
			t.Fatal("invalid native skin binding", binding)
		}
		o, err := offer(d, binding.Mall)
		if err != nil || o.CostItem != binding.Piece || o.Rewards[0][0].Item != binding.Skin {
			t.Fatal("mall binding mismatch", binding)
		}
		for _, board := range binding.Boards {
			found := false
			for _, tile := range fiveHillTiles(board) {
				for _, p := range tile.Rewards {
					if p.Item == binding.Piece {
						found = true
					}
				}
			}
			if !found {
				t.Fatal("skin piece missing board producer", binding)
			}
		}
		r := actor(binding.Mall)
		world := &storage.Role{Attributes: map[string]any{}}
		if _, err = e.FiveHillLocal(world, r, "enterAct", gameconfig.Row{"activityId": int64(863)}); err != nil {
			t.Fatal(err)
		}
		r.Set(Key(13005, binding.Piece), o.Cost*o.Limit)
		if _, _, err = e.FiveHillLocalGiftPurchase(world, r, map[string]any{"mallId": o.ID, "count": o.Limit}); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(13005, binding.Piece)) != 0 || Get(r, Key(13005, binding.Skin)) != o.Limit {
			t.Fatal("skin exchange assets differ")
		}
		raw, _ := json.Marshal(r)
		var restored storage.Role
		if err = json.Unmarshal(raw, &restored); err != nil {
			t.Fatal(err)
		}
		if _, _, err = e.FiveHillLocalGiftPurchase(world, &restored, map[string]any{"mallId": o.ID, "count": int64(1)}); !IsRefusal(err) {
			t.Fatal("exchange repeated after reload", err)
		}
	}
	seen := map[int64]fiveHillTile{}
	for _, board := range fiveHillCatalog.Boards {
		for _, tile := range board.Tiles {
			if old, ok := seen[tile.Event]; ok && (!reflect.DeepEqual(old.Rewards, tile.Rewards) || old.Score != tile.Score) {
				t.Fatal("shared event has different preview/settlement", tile.Event)
			}
			seen[tile.Event] = tile
		}
		r := actor(board.ID)
		world := &storage.Role{Attributes: map[string]any{}}
		if _, err = e.FiveHillLocal(world, r, "enterAct", gameconfig.Row{"activityId": int64(863)}); err != nil {
			t.Fatal(err)
		}
		p, err := readPrivate[FiveHillJourney](r, fiveHillLocalKey)
		if err != nil {
			t.Fatal(err)
		}
		tile := board.Tiles[1]
		p.Board, p.Pos, p.Pending = board.ID, tile.ID, tile.Event
		if err = writePrivate(r, fiveHillLocalKey, p); err != nil {
			t.Fatal(err)
		}
		if _, err = e.FiveHillLocal(world, r, "executeEvent", gameconfig.Row{"activityId": int64(863)}); err != nil {
			t.Fatal(err)
		}
		for _, prize := range tile.Rewards {
			if Get(r, Key(13005, prize.Item)) != prize.Count {
				t.Fatal("board settlement differs from catalog", board.ID, prize)
			}
		}
		if _, err = e.FiveHillLocal(world, r, "executeEvent", gameconfig.Row{"activityId": int64(863)}); !IsRefusal(err) {
			t.Fatal("event claimed twice", err)
		}
	}
}
