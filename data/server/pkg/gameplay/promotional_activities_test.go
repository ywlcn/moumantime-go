package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestPromotionalCatalogAndNativeWire(t *testing.T) {
	e := teamPveTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
	var fixtures []any
	for _, d := range promotionalActivities.Definitions {
		r.Set(Key(2004, d.Unlock), 1)
		for _, o := range d.Mall {
			if o.RechargeID > 0 {
				p := e.Config.Get("RechargePrice", o.RechargeID)
				if p == nil || p.N("tong_bao") != o.Cost || p.N("vip_exp") < 0 {
					t.Fatal("wrong native price", o.ID)
				}
			}
			for _, slot := range o.Rewards {
				if len(slot) != 1 || e.Config.Get("Item", slot[0].Item) == nil || slot[0].Count <= 0 {
					t.Fatal("invalid fixed reward", o.ID)
				}
			}
		}
		detail, err := e.GenericActivityDetail(r, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		fixtures = append(fixtures, detail)
	}
	if target := os.Getenv("PROMOTIONAL_WIRE_OUTPUT"); target != "" {
		raw, _ := json.Marshal(fixtures)
		if err := os.WriteFile(target, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPromotionalRechargePaidFreeReplayReset(t *testing.T) {
	e := teamPveTestEngine(t)
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
	r.Set(Key(2004, 1060), 1)
	r.Set(Key(2004, 1002), 1)
	r.Set(1015, 9999)
	snapshot := func() string { raw, _ := json.Marshal(r); return string(raw) }
	if _, err := e.GenericActivityClaim(r, 870, []int64{1}, false); !IsRefusal(err) {
		t.Fatal("historical recharge counted", err)
	}
	nonce := fmt.Sprintf("%016x%s", e.Sec(), "12345678901234567890123456789012")
	before := snapshot()
	if _, err := e.TongBaoRecharge(r, 869, 101, nonce, 1); !IsRefusal(err) || snapshot() != before {
		t.Fatal("insufficient payment changed state", err)
	}
	if err := e.Grant(r, NewAward(), 101035, 10000); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityCommand(r, 869, "buyMall", map[string]any{"mallId": int64(101), "count": int64(1)}); !IsRefusal(err) {
		t.Fatal("paid route bypass")
	}
	for _, id := range []int64{869, 870} {
		if _, err := e.GenericActivityCommand(r, id, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := e.activityProgress(r, 870)
	if p.Recharge != 0 {
		t.Fatal("free reward increased recharge")
	}
	if _, err := e.TongBaoRecharge(r, 869, 101, nonce, 2); err != nil {
		t.Fatal(err)
	}
	p, _ = e.activityProgress(r, 870)
	if p.Recharge != 1 {
		t.Fatal("fulfilled payment not counted", p.Recharge)
	}
	before = snapshot()
	if _, err := e.TongBaoRecharge(r, 869, 101, nonce, 2); err != nil || before != snapshot() {
		t.Fatal("replay changed fulfilment", err)
	}
	if _, err := e.TongBaoRecharge(r, 869, 101, nonce, 3); !IsRefusal(err) {
		t.Fatal("daily limit ignored")
	}
	if _, err := e.GenericActivityClaim(r, 870, []int64{1}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityClaim(r, 870, []int64{1}, false); !IsRefusal(err) {
		t.Fatal("duplicate award")
	}
	raw := snapshot()
	var restored storage.Role
	if err := json.Unmarshal([]byte(raw), &restored); err != nil {
		t.Fatal(err)
	}
	r = &restored
	if _, err := e.GenericActivityClaim(r, 870, []int64{1}, false); !IsRefusal(err) {
		t.Fatal("reload duplicate award")
	}
	now = now.Add(24 * time.Hour)
	nonce = fmt.Sprintf("%016x%s", e.Sec(), "22345678901234567890123456789012")
	if _, err := e.TongBaoRecharge(r, 869, 101, nonce, 1); err != nil {
		t.Fatal("daily reset", err)
	}
	p, _ = e.activityProgress(r, 870)
	if p.Recharge != 2 || !p.Claim[objectiveKey(1, 0)] {
		t.Fatal("daily reset lost weekly ledger")
	}
	now = now.Add(7 * 24 * time.Hour)
	p, _ = e.activityProgress(r, 870)
	if p.Recharge != 0 || p.Claim[objectiveKey(1, 0)] {
		t.Fatal("next campaign retained old score")
	}
}

func TestPromotionalAllPaidPacksCreditAndGrant(t *testing.T) {
	e := teamPveTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
	r.Set(Key(2004, 1060), 1)
	r.Set(Key(2004, 1002), 1)
	if err := e.Grant(r, NewAward(), 101035, 10000); err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%s", e.Sec(), "32345678901234567890123456789012")
	sum := int64(0)
	for _, o := range promotionalActivities.Definitions[0].Mall {
		if o.RechargeID == 0 {
			continue
		}
		before := map[int64]int64{}
		want := map[int64]int64{}
		for _, slot := range o.Rewards {
			for _, p := range slot {
				before[p.Item] = Get(r, Key(13005, p.Item))
				want[p.Item] += p.Count
			}
		}
		if _, err := e.TongBaoRecharge(r, 869, o.ID, nonce, o.ID); err != nil {
			t.Fatal(o.ID, err)
		}
		for item, count := range want {
			if Get(r, Key(13005, item))-before[item] != count {
				t.Fatal("catalog grant mismatch", o.ID, item)
			}
		}
		sum += e.Config.Get("RechargePrice", o.RechargeID).N("vip_exp")
	}
	p, _ := e.activityProgress(r, 870)
	if p.Recharge != sum {
		t.Fatal("actual paid score mismatch")
	}
}
