package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestExpandedActivityCatalogPurchasesAndNativeCategories(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	if expandedCatalogError != nil {
		t.Fatal(expandedCatalogError)
	}
	fixtures := []any{}
	for _, section := range expandedCatalog {
		var base ActivityDefinition
		for _, d := range genericActivityDefinitions() {
			if d.ID == section.ActivityID {
				base = d
			}
		}
		if base.ID == 0 {
			t.Fatal("unknown catalog activity", section.ActivityID)
		}
		r := &storage.Role{ID: section.ActivityID, Account: fmt.Sprint("catalog-", section.ActivityID), Attributes: map[string]any{}}
		r.Set(Key(2004, base.Unlock), 1)
		r.Set(1061, 1)
		detail, err := e.GenericActivityDetail(r, base.ID)
		if err != nil {
			t.Fatalf("detail %d: %v", base.ID, err)
		}
		fixtures = append(fixtures, detail)
		rows := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mallConfig"].([]any)
		for _, offer := range section.Offers {
			for _, theme := range baseShopThemes {
				if theme.ActivityID == base.ID && theme.MallID == offer.ID {
					offer.Rewards = nil
					for _, slot := range theme.Rewards {
						offer.Rewards = append(offer.Rewards, slot[0])
					}
				}
			}
			t.Run(fmt.Sprintf("%d/%d", base.ID, offer.ID), func(t *testing.T) {
				found := false
				for _, raw := range rows {
					mall := raw.(map[string]any)
					row := mall["mallTempMsg"].(map[string]any)
					if row["id"] != offer.ID {
						continue
					}
					found = true
					if row["name"] != offer.Name || row["shopType"] != offer.ShopType || row["param"] != offer.Param || mall["fundParam"] != "" {
						t.Fatalf("native classification differs: %+v", row)
					}
				}
				if !found {
					t.Fatal("offer missing from client detail")
				}
				actor := &storage.Role{ID: r.ID, Account: r.Account, Attributes: map[string]any{}}
				actor.Set(Key(2004, base.Unlock), 1)
				actor.Set(Key(13005, offer.CostItem), offer.Cost*offer.Limit)
				out, err := e.GenericActivityCommand(actor, base.ID, "buyMall", map[string]any{"mallId": offer.ID, "count": offer.Limit})
				if err != nil {
					t.Fatal(err)
				}
				award := out.(*Award)
				if len(award.IDs) != len(offer.Rewards) {
					t.Fatalf("unexpected award: %+v", award)
				}
				want := map[int64]int64{offer.CostItem: 0}
				for i, v := range offer.Rewards {
					want[v.Item] += v.Count * offer.Limit
					if award.IDs[i] != Key(13005, v.Item) || award.Counts[i] != v.Count*offer.Limit {
						t.Fatal("award mismatch", award)
					}
				}
				for item, n := range want {
					if Get(actor, Key(13005, item)) != n {
						t.Fatalf("inventory %d got %d want %d", item, Get(actor, Key(13005, item)), n)
					}
				}
				encoded, _ := json.Marshal(actor)
				var reloaded storage.Role
				if err = json.Unmarshal(encoded, &reloaded); err != nil {
					t.Fatal(err)
				}
				before, _ := json.Marshal(reloaded)
				if _, err = e.GenericActivityCommand(&reloaded, base.ID, "buyMall", map[string]any{"mallId": offer.ID, "count": int64(1)}); err == nil {
					t.Fatal("limit lost after reload")
				}
				after, _ := json.Marshal(reloaded)
				if !reflect.DeepEqual(before, after) {
					t.Fatal("refused purchase mutated role")
				}
			})
		}
	}
	if path := os.Getenv("SHIGUANG_EXPANDED_CATALOG_FIXTURE"); path != "" {
		b, _ := json.MarshalIndent(fixtures, "", "  ")
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExpandedActivityCatalogDailyResetAndInsufficientFunds(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Account: "catalog-reset", Attributes: map[string]any{}}
	r.Set(Key(2004, 8028), 1)
	args := map[string]any{"mallId": int64(101), "count": int64(1)}
	before, _ := json.Marshal(r)
	if _, err = e.GenericActivityCommand(r, 832, "buyMall", args); err == nil {
		t.Fatal("free purchase allowed")
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("insufficient funds changed role")
	}
	r.Set(Key(13005, 101000), 1000)
	args["count"] = int64(3)
	if _, err = e.GenericActivityCommand(r, 832, "buyMall", args); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityCommand(r, 832, "buyMall", args); err == nil {
		t.Fatal("daily limit ignored")
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.GenericActivityCommand(r, 832, "buyMall", args); err != nil {
		t.Fatal("daily reset", err)
	}
	if Get(r, Key(13005, 105001)) != 30 || Get(r, Key(13005, 101000)) != 730 {
		t.Fatal("daily reward/cost mismatch")
	}
}
