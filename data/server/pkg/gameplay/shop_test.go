package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestShopOriginalResetAndConfiguredPrice(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	e.ShopReset(r)
	for _, row := range cfg.Tables["Shop"] {
		r.Set(Key(1018, row.N("tid")), 7)
	}
	now = now.Add(24 * time.Hour)
	e.ShopReset(r)
	for _, row := range cfg.Tables["Shop"] {
		want := int64(7)
		if row.N("reset_type") == 1 || row.N("reset_type") == 2 {
			want = 0
		}
		if Get(r, Key(1018, row.N("tid"))) != want {
			t.Fatal("day/week reset", row.N("tid"))
		}
	}
	now = time.Date(2026, 12, 1, 12, 0, 0, 0, now.Location())
	e.ShopReset(r)
	for _, row := range cfg.Tables["Shop"] {
		if row.N("reset_type") == 3 && Get(r, Key(1018, row.N("tid"))) != 0 {
			t.Fatal("month reset")
		}
	}
	// Exercise an actual configured price without altering production config.
	checked := false
	for _, row := range cfg.Tables["Shop"] {
		if row.B("buy_add") || row.N("buy_limit") > 0 && row.N("buy_limit") < 3 {
			continue
		}
		kind := cfg.Get("ShopType", row.N("type"))
		r.Set(Key(2004, kind.N("unlock_mod")), 1)
		if ok, err := e.Check(r, row["condition"], 0); err != nil || !ok {
			continue
		}
		if ok, err := e.Check(r, row["ext_condition"], 0); err != nil || !ok {
			continue
		}
		if row.N("show_day") > e.ServerOpenDay(r) || row.N("type") == 103 || row.B("single_buy_limit") {
			continue
		}
		r.Set(Key(1018, row.N("tid")), 0)
		r.Set(Key(13005, row.N("cost_item")), 1000000)
		_, err := e.ShopBuyNoUse(r, []ShopEntry{{ID: row.N("tid"), Count: 3}})
		if err != nil {
			continue
		}
		want := 3 * row.N("cost_count")
		if Get(r, Key(13005, row.N("cost_item"))) != 1000000-want {
			t.Fatal("configured price", row.N("tid"))
		}
		checked = true
		break
	}
	if !checked {
		t.Fatal("no configured purchase exercised")
	}
}

func TestShopOrdinaryConsumablesStayInInventory(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(5001, 1)
	r.Set(Key(2004, 110), 1)
	r.Set(Key(13005, 101000), 1000)
	for _, id := range []int64{10004, 10005} {
		row := cfg.Get("Shop", id)
		a, err := e.ShopBuy(r, []ShopEntry{{ID: id, Count: 1}})
		if err != nil {
			t.Fatal(id, err)
		}
		if len(a) != 1 || len(a[0].IDs) != 1 || a[0].IDs[0] != Key(13005, row.N("item")) || Get(r, Key(13005, row.N("item"))) != 1 {
			t.Fatal("ordinary item was used instead of stored", id, a)
		}
	}
	if Get(r, Key(13005, 101000)) != 955 || Get(r, Key(13005, 101038)) != 0 {
		t.Fatal("wrong ordinary purchase charge or stamina changed")
	}
	// Original type 107 resource shop retains buy-and-use behavior.
	for _, level := range []int64{0, 11} {
		r.Set(5001, level)
		if _, err := e.ShopBuy(r, []ShopEntry{{ID: 20000, Count: 1}}); err == nil || Get(r, Key(13005, 101000)) != 955 {
			t.Fatal("inclusive level range bypassed", level, err)
		}
	}
	r.Set(5001, 10)
	a, err := e.ShopBuy(r, []ShopEntry{{ID: 20000, Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if len(a[0].IDs) != 1 || a[0].IDs[0] != Key(13005, 100002) || a[0].Counts[0] != 1000 || Get(r, Key(13005, 200000)) != 0 {
		t.Fatal("107 resource not used", a)
	}
}
