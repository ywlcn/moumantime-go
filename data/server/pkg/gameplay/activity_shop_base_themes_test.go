package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBatch17BaseShopThemesPurchaseAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 28, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	for _, row := range baseShopThemes {
		t.Run(fmt.Sprintf("%d/%d", row.ActivityID, row.MallID), func(t *testing.T) {
			r := &storage.Role{ID: row.ActivityID, Account: "base-theme", Attributes: map[string]any{}}
			r.Set(1061, 1)
			r.Set(Key(2004, 5150), true)
			var offers []ActivityOffer
			if row.ActivityID == 805 {
				r.Set(Key(2004, 8029), true)
				offers = skyBattleShopOffers()
			} else if row.ActivityID == 816 {
				offers = joyCivilShopOffers()
			} else if row.ActivityID == 817 {
				offers = joySkyShopOffers()
			} else {
				base := activityDefinitionByID(row.ActivityID)
				r.Set(Key(2004, base.Unlock), true)
				d, er := e.genericDefinition(r, row.ActivityID)
				if er != nil {
					t.Fatal(er)
				}
				offers = d.Mall
			}
			var o ActivityOffer
			for _, v := range offers {
				if v.ID == row.MallID {
					o = v
				}
			}
			if o.ID == 0 {
				t.Fatal("missing offer")
			}
			if o.RechargeID > 0 || o.NativeMall != nil {
				t.Skip("native recharge preserved")
			}
			r.Set(Key(13005, o.CostItem), o.Cost*100+1000)
			p, er := e.activityProgress(r, row.ActivityID)
			if er != nil {
				t.Fatal(er)
			}
			p.Options["mall:"+fmt.Sprint(o.ID)] = make([]int64, len(o.Rewards))
			if er = saveActivityProgress(r, row.ActivityID, p); er != nil {
				t.Fatal(er)
			}
			args := map[string]any{"activityId": row.ActivityID, "mallId": row.MallID, "count": int64(1)}
			before := Get(r, Key(13005, o.CostItem))
			out, er := e.GenericActivityCommand(r, row.ActivityID, "buyMall", args)
			if er != nil {
				t.Fatal(er)
			}
			if len(out.(*Award).IDs) == 0 {
				t.Fatal("empty themed award")
			}
			expected := map[int64]int64{o.CostItem: before - o.Cost}
			for _, slot := range o.Rewards {
				expected[slot[0].Item] += slot[0].Count
			}
			for item, count := range expected {
				if Get(r, Key(13005, item)) != count {
					t.Fatalf("inventory %d got %d want %d", item, Get(r, Key(13005, item)), count)
				}
			}
			encoded, _ := json.Marshal(r)
			var reload storage.Role
			if er = json.Unmarshal(encoded, &reload); er != nil {
				t.Fatal(er)
			}
			args["count"] = o.Limit
			if _, er = e.GenericActivityCommand(&reload, row.ActivityID, "buyMall", args); !IsRefusal(er) {
				t.Fatal("reload cap", er)
			}
		})
	}
}
