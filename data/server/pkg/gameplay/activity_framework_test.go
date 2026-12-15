package gameplay

import (
	"encoding/json"
	"math"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestActivityFrameworkCatalogAndWire(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Attributes: map[string]any{}}
	r.Set(5001, 10)
	r.Set(1061, 1)
	r.Set(1052, 42)
	r.Set(2052, "original union")
	r.Set(1051, 1)
	r.Set(7001, "fixture")
	fixtures := []any{}
	for _, d := range genericActivityDefinitions() {
		r.Set(Key(2004, d.Unlock), 1)
		for _, c := range d.Conditions {
			all := append([]ActivitySlots{c.Normal}, c.Paid...)
			for _, slots := range all {
				for _, slot := range slots {
					for _, v := range slot {
						if cfg.Get("Item", v.Item) == nil || v.Count <= 0 {
							t.Fatalf("invalid prize %d %+v", d.ID, v)
						}
					}
				}
			}
		}
		for _, o := range d.Mall {
			if o.Cost > 0 && cfg.Get("Item", o.CostItem) == nil {
				t.Fatal("invalid cost", d.ID)
			}
			for _, slot := range o.Rewards {
				for _, v := range slot {
					if cfg.Get("Item", v.Item) == nil {
						t.Fatal("invalid mall prize", v)
					}
				}
			}
		}
		if d.Rank > 0 && cfg.Get("Rank", d.Rank) == nil {
			t.Fatal("invalid rank", d.Rank)
		}
		if err = e.GenericActivityObserve(r); err != nil {
			t.Fatal(err)
		}
		detail, err := e.GenericActivityDetail(r, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		fixtures = append(fixtures, detail)
	}
	// The maximum composite option attribute remains an exact JS integer.
	if Key(59063, 100*(10*(808*100000+2)+2)+99) > 9007199254740991 {
		t.Fatal("unsafe client option key")
	}
	for _, v := range []any{int8(1), uint8(1), int16(1), uint16(1), int32(1), uint32(1), int64(1), uint64(1), float64(1)} {
		if n, ok := activityNumber(v); !ok || n != 1 {
			t.Fatalf("wire integer rejected: %T", v)
		}
	}
	for _, v := range []any{float64(1.1), math.Inf(1), math.NaN(), uint64(math.MaxUint64), "1", true} {
		if _, ok := activityNumber(v); ok {
			t.Fatalf("invalid number accepted: %T", v)
		}
	}
	if path := os.Getenv("SHIGUANG_ACTIVITY_WIRE_FIXTURE"); path != "" {
		b, err := json.MarshalIndent(fixtures, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Verified receipt replay is distinct from inventing paid client entitlements.
	r.Set(1052, 43)
	r.Set(2052, "later union")
	r.Set(1051, 3)
	group, err := e.GenericActivityQuery(r, []*storage.Role{r}, 802, "getGroupInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	u := group.(map[string]any)["unionInfoList"].([]any)[0].(map[string]any)
	if u["unionId"] != int64(42) || u["unionName"] != "original union" {
		t.Fatal("participation mixed old ID with new union", u)
	}
	if err = e.RecordActivityRecharge(r, 802, "receipt-a", 10); err != nil {
		t.Fatal(err)
	}
	if err = e.RecordActivityRecharge(r, 802, "receipt-a", 10); err != nil {
		t.Fatal(err)
	}
	if err = e.RecordActivityRecharge(r, 802, "receipt-a", 11); err == nil {
		t.Fatal("receipt payload changed")
	}
	out, err := e.GenericActivityQuery(r, []*storage.Role{r}, 802, "getUnionRechargeNameList", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["rechargeUser"].([]any)) != 1 {
		t.Fatal("real receipt missing from union list")
	}
	if _, err = e.GenericActivityClaim(r, 802, []int64{2}, false); err != nil {
		t.Fatal(err)
	}
	names, err := e.GenericActivityQuery(r, []*storage.Role{r}, 802, "getUnionRechargeRewardNameList", map[string]any{"conditionId": int64(2)})
	if err != nil || len(names.([]string)) != 1 || names.([]string)[0] != "fixture" {
		t.Fatal("union claim history", names, err)
	}
	// The selected theme affects the actual delivered item, not only a UI flag.
	r.Set(Key(13005, 101000), 1000)
	if _, err = e.GenericActivityCommand(r, 807, "setReplaceIndex", map[string]any{"index": int64(2)}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityCommand(r, 807, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 144002)) != 1 || Get(r, Key(13005, 144001)) != 0 {
		t.Fatal("replacement prize ignored")
	}
	r.Set(5001, 20)
	// Keep shared repeat-objective coverage independent of the anniversary's
	// native day-based schedule.
	repeatDef := anniversaryFundDefinition()
	repeatDef.Conditions = []ActivityObjective{{ID: 3, Type: 7, Target: 5, Attribute: 5001, RepeatAfter: 10, Normal: ActivitySlots{{{101000, 5}}}}}
	p808, err := e.activityProgress(r, 808)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.claimGenericActivity(r, repeatDef, p808, []int64{3}, false); err != nil {
		t.Fatal(err)
	}
	if err != nil || p808.Repetitions[3] != 2 {
		t.Fatal("repeat pass chest count", err)
	}
	if _, err = e.claimGenericActivity(r, repeatDef, p808, []int64{3}, false); err == nil {
		t.Fatal("repeat chest replayed")
	}
	// Ad clients may send buyMall as well as adBuy; both share the same limit.
	if _, err = e.GenericActivityCommand(r, 802, "buyMall", map[string]any{"mallId": int64(2), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityCommand(r, 802, "adBuy", map[string]any{"mallId": int64(2), "buyCount": int64(1)}); err == nil {
		t.Fatal("ad route bypassed purchase limit")
	}
}
