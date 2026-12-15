package gameplay

import (
	"bytes"
	"encoding/json"
	"io"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestWonderTradeBuildBoundary(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var target int64
	for _, row := range cfg.Tables["Wonder"] {
		for _, raw := range row.A("skill_list") {
			s := cfg.Get("Skill", number(raw))
			if s.N("effect") == 9201 && s.N("effect_arg") == 15 {
				target = row.N("tid")
			}
		}
	}
	if target == 0 {
		t.Fatal("trade wonder not found")
	}
	for _, phase := range []string{"idle", "boundary", "active", "overdue"} {
		t.Run(phase, func(t *testing.T) {
			now := time.Unix(1800000000, 0)
			e := &Engine{Config: cfg, Now: func() time.Time { return now }}
			r := &storage.Role{Account: "boundary", Attributes: map[string]any{}}
			r.Set(Key(2004, 157), 1)
			r.Set(Key(2004, 998), 1)
			r.Set(Key(1126, 1), 1)
			r.Set(Key(3126, 1), 10000)
			r.Set(Key(13005, 110167), 1000000000)
			for _, row := range cfg.Tables["Wonder"] {
				if row.N("tid") == target {
					break
				}
				r.Set(Key(16095, row.N("tid")), 1)
			}
			oldLo, oldHi, duration, er := e.tradeIncome(r)
			if er != nil {
				t.Fatal(er)
			}
			old := oldLo[1] + (oldHi[1]-oldLo[1])/2
			if phase != "idle" {
				if _, er = e.Trade(r, "trade", nil); er != nil {
					t.Fatal(er)
				}
				switch phase {
				case "boundary":
					now = now.Add(time.Duration(duration) * time.Second)
				case "active":
					now = now.Add(time.Second)
				case "overdue":
					now = now.Add(time.Duration(duration+1) * time.Second)
				}
			}
			if er = e.BuildWonder(r, target); er != nil {
				t.Fatal(er)
			}
			v, er := readPrivate[TradeState](r, "trade")
			if er != nil {
				t.Fatal(er)
			}
			lo, hi, _, er := e.tradeIncome(r)
			if er != nil {
				t.Fatal(er)
			}
			updated := lo[1] + (hi[1]-lo[1])/2
			if updated <= old {
				t.Fatalf("missing bonus %d <= %d", updated, old)
			}
			want := updated
			if phase == "active" || phase == "overdue" {
				want = old
			}
			if v.Round[1] != want {
				t.Fatalf("round got %d want %d", v.Round[1], want)
			}
			if phase == "boundary" || phase == "overdue" {
				if v.Pending[1] != old {
					t.Fatalf("past income changed %v", v.Pending)
				}
			}
		})
	}
}

func TestWonderRNGBoundsAndFailure(t *testing.T) {
	rng := &wonderRNG{r: bytes.NewReader(make([]byte, 8))}
	if n, err := rng.below(1); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := rng.below(0); !IsRefusal(err) {
		t.Fatal(err)
	}
	if _, err := rng.below(2); err != io.EOF {
		t.Fatal(err)
	}
	// For bound 3, zero is rejected; the next value 5 yields 2.
	b := make([]byte, 16)
	b[8] = 5
	if n, err := (&wonderRNG{r: bytes.NewReader(b)}).below(3); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func TestWonderBuildAllEffectsAndVisit(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 157), 1)
	r.Set(7095, 1)
	r.Set(Key(13005, 110167), 1000000000)
	r.Set(Key(13005, 101000), 100000)
	if err = e.BuildWonder(r, 2); !IsRefusal(err) {
		t.Fatal("order", err)
	}
	power := int64(0)
	for _, row := range cfg.Tables["Wonder"] {
		id := row.N("tid")
		if err = e.BuildWonder(r, id); err != nil {
			t.Fatal("build", id, err)
		}
		power += row.N("add_power")
		if err = e.BuildWonder(r, id); !IsRefusal(err) {
			t.Fatal("duplicate", err)
		}
	}
	if e.wonderPower(r) != power {
		t.Fatal("power")
	}
	b, err := e.wonderMarketBonus(r)
	if err != nil || b <= 0 {
		t.Fatal("market", b, err)
	}
	for _, fix := range []int64{8, 13, 15, 27, 30, 38} {
		v, er := e.fixedPropertyBonus(r, fix)
		if er != nil || v <= 0 {
			t.Fatal("missing fix", fix, v, er)
		}
	}
	for _, index := range []int{0, 1, 3} {
		_, rate, er := e.giantDevelopmentBonus(r, 301001, index)
		if er != nil || rate <= 0 {
			t.Fatal("giant bonus", index, rate, er)
		}
	}
	props, err := e.productionProps(r, 0)
	if err != nil || props[9910] <= 0 || props[9928] <= 0 {
		t.Fatal("migration", props, err)
	}
	raw, _ := json.Marshal(r)
	var loaded storage.Role
	json.Unmarshal(raw, &loaded)
	if e.wonderPower(&loaded) != power {
		t.Fatal("power reload")
	}
	// Highest tier cannot be stopped by the next-tier prompt, and exercises buffered draws.
	r.Set(7095, 20)
	before := Get(r, Key(13005, 110167))
	if _, err = e.WonderVisit(r, "startVisit", 0); err != nil {
		t.Fatal(err)
	}
	v, _ := readPrivate[wonderVisits](r, wonderReceiptKey)
	if v.Active == nil || v.Active.Local <= 0 || v.Active.Foreign != v.Active.People-v.Active.Local {
		t.Fatal("receipt", v)
	}
	receipt, _ := json.Marshal(v.Active)
	if _, err = e.WonderVisit(r, "finishVisit", 0); !IsRefusal(err) {
		t.Fatal("early finish", err)
	}
	now = now.Add(31 * time.Second)
	out, err := e.WonderVisit(r, "finishVisit", 0)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["awardData"] == nil || Get(r, Key(13005, 110167)) != before+10 {
		t.Fatal("actual award", out)
	}
	v, _ = readPrivate[wonderVisits](r, wonderReceiptKey)
	if len(v.History) != 1 || !v.History[0].Claimed {
		t.Fatal("receipt not recorded")
	}
	v.History[0].Claimed = false
	after, _ := json.Marshal(v.History[0])
	if string(after) != string(receipt) {
		t.Fatal("receipt changed at claim")
	}
	if _, err = e.WonderVisit(r, "finishVisit", 0); !IsRefusal(err) {
		t.Fatal("repeat", err)
	}
}

func TestWonderBatchCrossDayAndPrivilege(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 15, 59, 50, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 157), 1)
	r.Set(7095, 20)
	r.Set(Key(13005, 101000), 10000)
	if _, err = e.WonderVisit(r, "startBatchVisit", 2); !IsRefusal(err) {
		t.Fatal("privilege", err)
	}
	if _, err = e.WonderVisit(r, "startVisit", 0); err != nil {
		t.Fatal(err)
	}
	now = now.Add(11 * time.Second)
	if err = e.WonderProject(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10095) != 0 || Get(r, 11095) == 0 {
		t.Fatal("cross day")
	}
	r.Set(Key(2004, 8001), 1)
	r.Set(Key(6161, cfg.Constants.N("ASSISTANT_VERSION")), now.Unix())
	before := Get(r, Key(13005, 101000))
	if _, err = e.WonderVisit(r, "startBatchVisit", 2); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10095) != 1 || Get(r, 13095) != 2 || Get(r, Key(13005, 101000)) != before {
		t.Fatal("old and new free visits charged", Get(r, 10095), Get(r, 13095))
	}
	if _, err = e.WonderVisit(r, "startBatchVisit", 5); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10095) != 5 || Get(r, 13095) != 6 || Get(r, Key(13005, 101000)) != before-1100 {
		t.Fatal("batch daily/price", Get(r, 10095), Get(r, 13095))
	}
}
