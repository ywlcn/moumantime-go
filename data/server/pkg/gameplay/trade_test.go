package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTradeProgressSettlementCardsAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := func() *storage.Role {
		return &storage.Role{Account: "trade-test", ID: 42, Attributes: map[string]any{}}
	}
	_, err = s.Transaction("trade-test", init, func(r *storage.Role) error {
		r.Set(Key(2004, 998), true)
		r.Set(5001, 29)
		for _, b := range cfg.Tables["Build"] {
			if b.N("type") == 2 {
				r.Set(Key(3020, b.N("tid")), 1)
				r.Set(Key(4020, b.N("tid")), 1000000)
			}
		}
		r.Set(Key(13005, 110178), 10)
		r.Set(Key(13005, 110131), 3)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(op string, a map[string]any, ok bool) any {
		t.Helper()
		var out any
		_, err := s.Transaction("trade-test", init, func(r *storage.Role) error { var err error; out, err = e.Trade(r, op, a); return err })
		if (err == nil) != ok {
			t.Fatalf("%s expected success=%v: %v", op, ok, err)
		}
		return out
	}
	load := func() *storage.Role {
		r, err := s.LoadOrCreate("trade-test", init)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	city := map[string]any{"tid": int64(1)}
	call("unlockBuild", city, false)
	call("chapter", city, true) // first negotiation precedes alliance in the original UI
	call("chapter", city, false)
	call("unlockBuild", city, true)
	call("unlockBuild", city, false)
	call("trade", nil, true)
	r := load()
	end := Get(r, 17126)
	if end != now.Unix()+1200 || Get(r, Key(3126, 1)) != 10000 {
		t.Fatal("initial trade timeline", end, r)
	}
	call("settle", nil, true)
	if Get(load(), 10126) != 0 {
		t.Fatal("settled before due")
	}
	now = now.Add(2 * time.Hour)
	call("settle", nil, true)
	r = load()
	if Get(r, 10126) != 5 || Get(r, 17126) != 0 || Get(r, 23126) != 6000 {
		t.Fatal("offline cap/timeline")
	}
	before := Get(r, Key(13005, 100011))
	a := call("settleAward", nil, true).(*Award)
	if len(a.IDs) != 2 || a.Counts[0] <= 0 || a.Counts[1] != 20 || Get(load(), Key(13005, 100011)) != before+a.Counts[0] {
		t.Fatal("settlement asset grant", a)
	}
	call("settleAward", nil, false)
	call("mission", city, false)
	call("stashWorkCard", map[string]any{"count": int64(3)}, true)
	call("setAutoUseWorkCard", map[string]any{"enable": true}, true)
	call("mission", city, true)
	r = load()
	if Get(r, Key(2126, 1)) != 1000101 || Get(r, 47126) != 2 {
		t.Fatal("mission/card deduction")
	}
	records := call("getUseWorkCardRecord", nil, true).(map[string]any)["recordList"].([]TradeCardRecord)
	if len(records) != 1 || records[0].ResTid != 100001 || records[0].CostCount != 1 {
		t.Fatal("card history", records)
	}
	call("backStashWorkCard", map[string]any{"count": int64(3)}, false)
	call("backStashWorkCard", map[string]any{"count": int64(2)}, true)
	if Get(load(), Key(13005, 110178)) != 9 {
		t.Fatal("card return accounting")
	}
	// Isolated fixture for higher-level instant trading; normal chapter gating was tested above.
	_, err = s.Transaction("trade-test", init, func(r *storage.Role) error { r.Set(Key(3126, 1), 10004); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call("instantGrant", map[string]any{"type": int64(0), "count": int64(1)}, true)
	if Get(load(), Key(13005, 101058)) != 4 {
		t.Fatal("free trade allowance")
	}
	call("instantGrant", map[string]any{"type": int64(1), "count": int64(4)}, false)
	if Get(load(), Key(13005, 110131)) != 3 {
		t.Fatal("refusal lost resources")
	}
	v := call("instantGrant", map[string]any{"type": int64(1), "count": int64(2)}, true).(map[string]any)
	if len(v["cityCoinList"].([]TradeCityIncome)) != 1 || Get(load(), Key(13005, 110131)) != 1 {
		t.Fatal("instant grant accounting")
	}
	encoded, _ := json.Marshal(load())
	var reloaded storage.Role
	if err = json.Unmarshal(encoded, &reloaded); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Trade(&reloaded, "getUseWorkCardRecord", nil); err != nil {
		t.Fatal(err)
	}
	if Get(&reloaded, 47126) != 0 || Get(&reloaded, Key(2126, 1)) != 1000101 {
		t.Fatal("durable trade progress")
	}
}

func TestTradeProductsAchievementsAndMultiCityIncome(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 43, Attributes: map[string]any{}}
	r.Set(Key(2004, 998), true)
	r.Set(5001, 29)
	if _, err = e.Trade(r, "unlockProduct", map[string]any{"tid": int64(1)}); err == nil {
		t.Fatal("unearned product")
	}
	r.Set(Key(3126, 1), 10010)
	r.Set(Key(3126, 2), 20003)
	r.Set(Key(1126, 1), true)
	r.Set(Key(1126, 2), true)
	if e.tradeLevel(r) != 15 {
		t.Fatal("total diplomacy level")
	}
	before, _, _, err := e.tradeIncome(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Trade(r, "unlockProduct", map[string]any{"tid": int64(1)}); err != nil {
		t.Fatal(err)
	}
	bonus, err := e.fixedPropertyBonus(r, 15)
	if err != nil || bonus != 20 {
		t.Fatal("product skill", bonus, err)
	}
	after, _, _, err := e.tradeIncome(r)
	if err != nil || after[1] <= before[1] {
		t.Fatal("product income modifier", err)
	}
	if _, err = e.Trade(r, "unlockProduct", map[string]any{"tid": int64(1)}); err == nil {
		t.Fatal("duplicate product")
	}
	if _, err = e.Trade(r, "gainAchieveAward", map[string]any{"tid": int64(1)}); err == nil {
		t.Fatal("unreached city achievement")
	}
	r.Set(Key(1126, 4), true)
	if _, err = e.Trade(r, "gainAchieveAward", map[string]any{"tid": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Trade(r, "gainAchieveAward", map[string]any{"tid": int64(1)}); err == nil {
		t.Fatal("duplicate achievement")
	}
	r.Set(Key(1126, 4), false)
	r.Set(Key(13005, 110131), 1)
	out, err := e.Trade(r, "instantGrant", map[string]any{"type": int64(1), "count": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	v := out.(map[string]any)
	a := v["award"].(*Award)
	cities := v["cityCoinList"].([]TradeCityIncome)
	if len(cities) != 2 || len(a.IDs) != 2 || a.Counts[0] != cities[0].Copper+cities[1].Copper {
		t.Fatal("client requires one aggregated copper award", v)
	}
	r.Set(Key(13005, 110131), 100000)
	if _, err = e.Trade(r, "instantGrant", map[string]any{"type": int64(1), "count": int64(100000)}); err != nil {
		t.Fatal("client max batch", err)
	}
	if Get(r, Key(13005, 110131)) != 0 {
		t.Fatal("max batch did not spend the edicts")
	}
	r.Set(Key(13005, 110131), 1)
	if _, err = e.Trade(r, "instantGrant", map[string]any{"type": int64(1), "count": int64(100001)}); err == nil {
		t.Fatal("batch above the client max")
	}
}

func TestTradeElapsedRoundsDoNotUseNewBonus(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 44, Attributes: map[string]any{}}
	r.Set(Key(2004, 998), true)
	r.Set(Key(1126, 1), true)
	r.Set(Key(1126, 2), true)
	r.Set(Key(3126, 1), 10010)
	r.Set(Key(3126, 2), 20003)
	lo, hi, duration, err := e.tradeIncome(r)
	if err != nil {
		t.Fatal(err)
	}
	expected := 2 * (lo[1] + (hi[1]-lo[1])/2)
	if _, err = e.Trade(r, "trade", nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Duration(2*duration) * time.Second)
	if _, err = e.Trade(r, "unlockProduct", map[string]any{"tid": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Trade(r, "settle", nil); err != nil {
		t.Fatal(err)
	}
	state, err := readPrivate[TradeState](r, "trade")
	if err != nil || state.Pending[1] != expected || Get(r, 10126) != 2 {
		t.Fatal("new skill altered already elapsed income", state.Pending, expected, err)
	}
}
