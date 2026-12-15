package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestDailyAdFreeRewardCooldownAndReplay(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792548000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	if _, err = e.EveryDayAdReward(r); err == nil {
		t.Fatal("locked reward accepted")
	}
	for _, b := range cfg.Tables["Build"] {
		if b.N("type") == 12 {
			r.Set(Key(3020, b.N("tid")), 1)
			break
		}
	}
	if err = e.AdViewed(r); err != nil {
		t.Fatal("free completion required start", err)
	}
	for i := int64(0); i < cfg.Constants.N("EVERYDAY_AD_COUNT"); i++ {
		if i > 0 {
			if _, err = e.EveryDayAdReward(r); err == nil {
				t.Fatal("cooldown bypass")
			}
			now = now.Add(time.Duration(cfg.Constants.N("EVERYDAY_AD_CD")) * time.Second)
		}
		if _, err = e.EveryDayAdReward(r); err != nil {
			t.Fatal("daily reward", i, err)
		}
		if err = e.AdViewed(r); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(r)
		r = &storage.Role{}
		if err = json.Unmarshal(raw, r); err != nil {
			t.Fatal(err)
		}
		if _, err = e.EveryDayAdReward(r); err == nil {
			t.Fatal("reload replay paid twice")
		}
	}
	now = now.Add(300 * time.Second)
	if _, err = e.EveryDayAdReward(r); err == nil {
		t.Fatal("daily cap bypass")
	}
	if Get(r, Key(13005, 101000)) != 100 || Get(r, 1136) != 5 {
		t.Fatal("configured reward totals")
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.EveryDayAdReward(r); err != nil || Get(r, 1136) != 1 {
		t.Fatal("day reset", err)
	}
}
