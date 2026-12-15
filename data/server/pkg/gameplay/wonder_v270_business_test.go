package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWonderBusinessEffects(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	fresh := func() *storage.Role {
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(Key(2004, 157), 1)
		r.Set(Key(13005, 110167), 1000000000)
		return r
	}
	buildAll := func(r *storage.Role) {
		t.Helper()
		for _, row := range cfg.Tables["Wonder"] {
			if er := e.BuildWonder(r, row.N("tid")); er != nil {
				t.Fatal(er)
			}
		}
	}
	t.Run("giant_combat_leadership_and_total_power", func(t *testing.T) {
		r := fresh()
		id := int64(102001)
		r.Set(Key(1022, id), 1)
		r.Set(Key(2022, id), 30)
		if er := e.CombatDerived(r); er != nil {
			t.Fatal(er)
		}
		if er := e.PowerDerived(r); er != nil {
			t.Fatal(er)
		}
		old, er := e.combatGiant(r, id, 1)
		if er != nil {
			t.Fatal(er)
		}
		soldiers := Get(r, Key(7099, id))
		total := Get(r, 62099)
		buildAll(r)
		if er = e.CombatDerived(r); er != nil {
			t.Fatal(er)
		}
		if er = e.PowerDerived(r); er != nil {
			t.Fatal(er)
		}
		g, er := e.combatGiant(r, id, 1)
		if er != nil {
			t.Fatal(er)
		}
		if g.Attack <= old.Attack || g.HP <= old.HP || Get(r, Key(7099, id)) <= soldiers || Get(r, 62099) <= total+e.wonderPower(r) {
			t.Fatal("missing actual giant effect", g, old, soldiers, Get(r, Key(7099, id)))
		}
		a := battle.Team{Giants: []battle.Giant{g}, Attack: g.Attack, HP: g.HP, MaxHP: g.HP, Leadership: Get(r, Key(7099, id))}
		b := battle.Team{Giants: []battle.Giant{old}, Attack: old.Attack, HP: old.HP, MaxHP: old.HP, Leadership: soldiers}
		result, er := battle.Run(e.Config, a, b, 17)
		if er != nil {
			t.Fatal(er)
		}
		if len(result.Report) == 0 {
			t.Fatal("battle had no actual actions")
		}
		power := Get(r, 62099)
		if er = e.PowerDerived(r); er != nil || Get(r, 62099) != power {
			t.Fatal("recompute stacked", er)
		}
	})
	t.Run("migration_old_interval_then_new_rate", func(t *testing.T) {
		r := fresh()
		r.Set(Key(2004, 162), 1)
		r.Set(5002, 1000000)
		r.Set(7002, 100000)
		state(r)["people:last"] = now.Unix()
		old, er := e.PeopleRate(r)
		if er != nil {
			t.Fatal(er)
		}
		now = now.Add(time.Second)
		buildAll(r)
		if Get(r, Key(13005, 100000)) != old {
			t.Fatal("past migration repriced")
		}
		next, er := e.PeopleRate(r)
		if er != nil || next <= old {
			t.Fatal("missing migration rate", next, old, er)
		}
		now = now.Add(time.Second)
		if er = e.SettlePeople(r); er != nil {
			t.Fatal(er)
		}
		if Get(r, Key(13005, 100000)) != old+next {
			t.Fatal("new migration not credited")
		}
	})
	t.Run("market_old_stock_and_new_additive_price", func(t *testing.T) {
		r := fresh()
		id := int64(100001)
		r.Set(Key(2004, 990), 1)
		r.Set(Key(5074, id), 1)
		r.Set(Key(13005, id), 1000000000)
		r.Set(Key(9074, id), 150)
		if er := e.MarketStock(r, id, []int64{1}, []int64{1}); er != nil {
			t.Fatal(er)
		}
		key := fmt.Sprintf("market:price:%d", id*100+1)
		old := state(r)[key]
		balance := Get(r, Key(13005, id))
		buildAll(r)
		if state(r)[key] != old {
			t.Fatal("repriced stock")
		}
		if er := e.MarketStock(r, id, []int64{2}, []int64{1}); er != nil {
			t.Fatal(er)
		}
		bonus, _ := e.wonderMarketBonus(r)
		lv := e.marketLevel(id, 1)
		unit := (lv.N("piece_count")*(1000+cfg.Get("WareHouse", 1).N("piece_rate")) + 999) / 1000
		expected := unit * cfg.Get("Market", id).N("price") * (1150 + bonus) / 1000000
		if state(r)[fmt.Sprintf("market:price:%d", id*100+2)] != expected || balance-Get(r, Key(13005, id)) != unit {
			t.Fatal("new price/cost")
		}
		now = now.Add(time.Duration(cfg.Get("Market", id).N("time")) * time.Second)
		if er := e.settleMarket(r, id); er != nil {
			t.Fatal(er)
		}
		if Get(r, Key(4074, id)) != old {
			t.Fatal("old sale income")
		}
	})
	t.Run("research_new_duration_old_end_frozen", func(t *testing.T) {
		r := fresh()
		r.Set(1007, 1)
		r.Set(Key(13005, 100001), 100000)
		if er := e.Research(r, 101); er != nil {
			t.Fatal(er)
		}
		end := Get(r, 5012)
		buildAll(r)
		if Get(r, 5012) != end {
			t.Fatal("reduced existing research")
		}
		now = time.Unix(end, 0)
		if er := e.FinishResearch(r); er != nil {
			t.Fatal(er)
		}
		r.Set(Key(13005, 100002), 100000)
		if er := e.Research(r, 102); er != nil {
			t.Fatal(er)
		}
		want, er := e.researchSeconds(r, cfg.Get("Tech", 102).N("dev_time"), 13)
		if er != nil {
			t.Fatal(er)
		}
		if Get(r, 5012)-now.Unix() != want || want >= cfg.Get("Tech", 102).N("dev_time") {
			t.Fatal("new research duration", want)
		}
	})
	t.Run("tour_land_actual_grant", func(t *testing.T) {
		r := fresh()
		buildAll(r)
		r.Set(Key(2004, 951), 1)
		r.Set(Key(13005, 101038), 1)
		row := cfg.Tables["Tour"][0]
		r.Set(Key(3020, row.N("tid")), 1)
		before := Get(r, Key(13005, 110005))
		if _, er := e.Tour(r, cfg.Get("Build", row.N("tid")).N("map"), false); er != nil {
			t.Fatal(er)
		}
		var want int64
		for i, v := range row.A("base_reward_item") {
			if number(v) == 110005 {
				want, _ = e.fixedValue(r, 8, number(row.A("base_reward_count")[i]))
			}
		}
		if want <= 0 || Get(r, Key(13005, 110005))-before != want || Get(r, Key(13005, 101038)) != 0 {
			t.Fatal("tour actual land reward", want)
		}
	})
	t.Run("mission_coin_actual_grant", func(t *testing.T) {
		r := fresh()
		buildAll(r)
		r.Set(Key(2004, 998), 1)
		r.Set(Key(1126, 1), 1)
		r.Set(Key(3126, 1), 10000)
		row := cfg.Get("TradeMission", 1000101)
		r.Set(Key(13005, row.N("cost_item")), row.N("cost_count"))
		before := Get(r, Key(13005, 100011))
		if _, er := e.Trade(r, "mission", map[string]any{"tid": int64(1)}); er != nil {
			t.Fatal(er)
		}
		want, _ := e.fixedValue(r, 27, row.N("award_count"))
		if Get(r, Key(13005, 100011))-before != want || want <= row.N("award_count") {
			t.Fatal("mission actual reward", want)
		}
	})
	t.Run("production_old_elapsed_new_rate", func(t *testing.T) {
		r := fresh()
		r.Set(Key(3020, 402), 1)
		r.Set(Key(2020, 402), 1)
		r.Set(Key(4020, 402), 10)
		r.Set(5020, now.Unix())
		p, er := e.productionProps(r, 402)
		if er != nil {
			t.Fatal(er)
		}
		item := cfg.Get("Build", 402).N("res_tid")
		before := Get(r, Key(13005, item))
		now = now.Add(10 * time.Second)
		buildAll(r)
		oldWant := int64(math.Floor(p[213]*1000)) * 10 / 1000
		if Get(r, Key(13005, item))-before != oldWant {
			t.Fatal("retroactive production", Get(r, Key(13005, item))-before, oldWant)
		}
		next, er := e.productionProps(r, 402)
		if er != nil || next[213] <= p[213] {
			t.Fatal("missing production bonus", next[213], p[213], er)
		}
		before = Get(r, Key(13005, item))
		now = now.Add(10 * time.Second)
		if er = e.SettleProduction(r); er != nil {
			t.Fatal(er)
		}
		got := Get(r, Key(13005, item)) - before
		want := int64(math.Floor(next[213]*1000)) * 10 / 1000
		if got < want || got > want+1 {
			t.Fatal("new rate not accrued", got, want)
		}
	})
}

func TestWonderHighestSamplingBudget(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 157), 1)
	r.Set(7095, 20)
	r.Set(Key(13005, 110167), 1000000000)
	for _, row := range cfg.Tables["Wonder"] {
		if err = e.BuildWonder(r, row.N("tid")); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	if _, err = e.WonderVisit(r, "startVisit", 0); err != nil {
		t.Fatal(err)
	}
	v, err := readPrivate[wonderVisits](r, wonderReceiptKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("rating20/all12: people=%d local independent draws=%d elapsed=%s", v.Active.People, v.Active.Local, time.Since(start))
	if time.Since(start) > 10*time.Second {
		t.Fatal("sampling exceeds conservative 10s test budget")
	}
}
