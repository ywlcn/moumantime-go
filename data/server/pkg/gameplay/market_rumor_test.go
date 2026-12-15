package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMarketRumorDailyRewardAndPrices(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792580000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 123456, Attributes: map[string]any{}}
	for _, mod := range []int64{990, 994, 996} {
		r.Set(Key(2004, mod), 1)
	}
	r.Set(Key(5074, 100001), 1)
	r.Set(Key(13005, 100001), 1000000000)
	if _, err = e.MarketRumorReward(r); err == nil {
		t.Fatal("reward without customer")
	}
	r.Set(Key(1022, 102046), 1)
	if err = e.MarketCustomer(r, 102046); err != nil {
		t.Fatal(err)
	}
	e.MarketDaily(r)
	var changed int64
	for _, row := range cfg.Tables["Market"] {
		if Get(r, Key(9074, row.N("tid"))) != 0 {
			changed++
		}
	}
	if changed < 3 || changed > 4 {
		t.Fatal("wrong rumor count", changed)
	}
	if err = e.MarketStock(r, 100001, []int64{1}, []int64{1}); err != nil {
		t.Fatal(err)
	}
	price := state(r)["market:price:10000101"]
	if _, err = e.MarketRumorReward(r); err != nil {
		t.Fatal(err)
	}
	money := Get(r, Key(13005, 100011))
	raw, _ := json.Marshal(r)
	r = &storage.Role{}
	if err = json.Unmarshal(raw, r); err != nil {
		t.Fatal(err)
	}
	if _, err = e.MarketRumorReward(r); err == nil {
		t.Fatal("repeated rumor reward")
	}
	if Get(r, Key(13005, 100011)) != money {
		t.Fatal("duplicate changed money")
	}
	now = now.Add(24 * time.Hour)
	e.MarketDaily(r)
	if state(r)["market:price:10000101"] != price {
		t.Fatal("rumor repriced existing goods")
	}
	if _, err = e.MarketRumorReward(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100011)) <= money {
		t.Fatal("next day reward missing")
	}
}

func TestStaticItemMergeTransaction(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	initial := func() *storage.Role {
		r := &storage.Role{Account: "merge_test", Attributes: map[string]any{}}
		r.Set(Key(13005, 110234), 40)
		return r
	}
	apply := func(n int64) error {
		_, err := store.Transaction("merge_test", initial, func(r *storage.Role) error { _, err := e.MergeItem(r, 110232, n); return err })
		return err
	}
	if err = apply(2); err != nil {
		t.Fatal(err)
	}
	if err = apply(1); err == nil {
		t.Fatal("insufficient merge accepted")
	}
	r, err := store.LoadOrCreate("merge_test", initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110234)) != 0 || Get(r, Key(13005, 110232)) != 2 {
		t.Fatal("merge inventory wrong")
	}
	if err = apply(-1); err == nil {
		t.Fatal("negative count accepted")
	}
}
