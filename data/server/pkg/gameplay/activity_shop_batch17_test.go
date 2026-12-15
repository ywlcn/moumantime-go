package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBatch17ShopPurchaseAndLaurelFund(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 28, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	for _, section := range batch17Shops.Shops {
		for _, o := range section.Offers {
			r := &storage.Role{ID: 1, Account: "batch17-shop", Attributes: map[string]any{}}
			d := activityDefinitionByID(section.ActivityID)
			r.Set(Key(2004, d.Unlock), true)
			r.Set(1061, 1)
			r.Set(Key(13005, 101000), 10000)
			args := map[string]any{"activityId": section.ActivityID, "mallId": o.ID, "count": int64(1)}
			nonce := fmt.Sprintf("%016x%032x", now.Unix(), o.ID)
			for i := 0; i < 2; i++ {
				_, er := e.LimitedReceipt(r, nonce, 1, "activity.buyMall", args, func(c *storage.Role) (any, error) {
					return e.GenericActivityCommand(c, section.ActivityID, "buyMall", args)
				})
				if er != nil {
					t.Fatal(section.ActivityID, o.ID, er)
				}
			}
			if Get(r, Key(13005, 101000)) != 10000-o.Cost || Get(r, Key(13005, o.Rewards[0].Item)) != o.Rewards[0].Count {
				t.Fatal("debit/replay/reward")
			}
			args["count"] = o.Limit
			if _, er := e.GenericActivityCommand(r, section.ActivityID, "buyMall", args); !IsRefusal(er) {
				t.Fatal("limit", er)
			}
		}
	}
	r := &storage.Role{ID: 2, Account: "batch17-fund", Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(Key(2004, 6151), true)
	r.Set(Key(13005, 101000), 10000)
	r.Set(Key(13005, 110356), 10)
	world := &storage.Role{ID: 3, Account: "world", Attributes: map[string]any{}}
	if _, _, _, err = e.LaurelCommand(world, r, "prayer", gameconfig.Row{}); err != nil {
		t.Fatal(err)
	}
	claim := map[string]any{"activityId": int64(868), "idList": []any{int64(38501)}}
	if _, err = e.GenericActivityCommand(r, 868, "getBattlePassRewards", claim); err != nil {
		t.Fatal("free", err)
	}
	for _, mid := range []int64{41001, 41002} {
		if _, err = e.GenericActivityCommand(r, 868, "buyMall", map[string]any{"activityId": int64(868), "mallId": mid, "count": int64(1)}); err != nil {
			t.Fatal("fundbuy", err)
		}
	}
	if _, err = e.GenericActivityCommand(r, 868, "getBattlePassRewards", claim); err != nil {
		t.Fatal("paid", err)
	}
	if _, err = e.GenericActivityCommand(r, 868, "getBattlePassRewards", claim); !IsRefusal(err) {
		t.Fatal("duplicate", err)
	}
	claim["idList"] = []any{int64(38502)}
	if _, err = e.GenericActivityCommand(r, 868, "getBattlePassRewards", claim); !IsRefusal(err) {
		t.Fatal("unearned", err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = e.GenericActivityCommand(r, 868, "getBattlePassRewards", claim); !IsRefusal(err) {
		t.Fatal("previous week progress", err)
	}
}

// The native fund cell displays the first reward only: diversity must be in
// that visible slot, and every configured reward must really be grantable.
func TestBatch17LaurelFundVisibleMainRewards(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	seen := [3]map[int64]bool{{}, {}, {}}
	for _, row := range batch17Shops.LaurelFund {
		layers := []ActivitySlots{row.Normal, row.Paid[0], row.Paid[1]}
		rowSeen := map[int64]bool{}
		for tier, slots := range layers {
			if len(slots) != 1 || len(slots[0]) != 1 {
				t.Fatal("main reward must be visible without hidden extras")
			}
			prize := slots[0][0]
			if rowSeen[prize.Item] {
				t.Fatal("same icon across tiers", row.ID)
			}
			rowSeen[prize.Item], seen[tier][prize.Item] = true, true
			r := &storage.Role{ID: 1, Attributes: map[string]any{}}
			if err := e.grantActivitySlots(r, NewAward(), slots, nil, 1); err != nil {
				t.Fatal(row.ID, tier, err)
			}
			if Get(r, Key(13005, prize.Item)) != prize.Count {
				t.Fatal("configured main reward not granted")
			}
		}
	}
	for tier, items := range seen {
		if len(items) < 6 {
			t.Fatal("repeated main icons", tier, items)
		}
	}
}
