package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMarketTutorialBatchesAndRestart(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792580000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 990), 1)
	r.Set(Key(5074, 100002), 1)
	r.Set(Key(13005, 100002), 1000000000)
	for round := int64(1); round <= 2; round++ {
		before := Get(r, Key(13005, 100002))
		if _, err = e.MarketGuide(r, false); err != nil {
			t.Fatal(err)
		}
		after := Get(r, Key(13005, 100002))
		if after >= before || Get(r, 33074) != round {
			t.Fatal("tutorial did not stock or advance")
		}
		if _, err = e.MarketGuide(r, false); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(13005, 100002)) != after || Get(r, 33074) != round {
			t.Fatal("duplicate stock charged")
		}
		if err = e.MarketStock(r, 100002, []int64{2}, []int64{1}); err == nil {
			t.Fatal("mixed tutorial stock accepted")
		}
		// A normal settle may sell the reserved stock before the guide arrives.
		if round == 2 {
			now = now.Add(time.Hour)
			if _, err = e.MarketAward(r); err != nil {
				t.Fatal(err)
			}
		}
		raw, _ := json.Marshal(r)
		r = &storage.Role{}
		if err = json.Unmarshal(raw, r); err != nil {
			t.Fatal(err)
		}
		if _, err = e.MarketGuide(r, true); err != nil {
			t.Fatal(err)
		}
		money := Get(r, Key(13005, 100011))
		if money <= 0 || Get(r, Key(2074, 10000201)) != 0 {
			t.Fatal("tutorial not settled")
		}
		if _, err = e.MarketGuide(r, true); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(13005, 100011)) != money {
			t.Fatal("duplicate tutorial reward")
		}
	}
	if _, err = e.MarketGuide(r, false); err == nil {
		t.Fatal("unlimited tutorial goods")
	}
	value, err := e.Value(r, []any{int64(176), []any{}})
	if err != nil || value != 2 {
		t.Fatal("guide condition not updated", value, err)
	}
}
