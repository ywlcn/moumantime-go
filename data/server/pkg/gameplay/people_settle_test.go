package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestPeopleAutomaticCardsExpiryCapacityAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	now := base
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	makeRole := func(capacity int64) *storage.Role {
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(5002, capacity)
		r.Set(Key(2004, 142), 1)
		r.Set(Key(2004, 162), 1)
		r.Set(Key(13005, 100002), 100000)
		r.Set(Key(13005, 110124), 3)
		return r
	}
	r := makeRole(10000)
	if err = e.SetAutoPeople(r, false, true); err != nil {
		t.Fatal(err)
	}
	if err = e.UseSummonCard(r, 1); err != nil {
		t.Fatal(err)
	}
	if err = e.UsePeopleAdd(r); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(r)
	var split storage.Role
	if err = json.Unmarshal(data, &split); err != nil {
		t.Fatal(err)
	}
	now = base.Add(301 * time.Second)
	if err = e.SettlePeople(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100000)) != 3201 || Get(r, 7002) != 0 || Get(r, 22002) != 301 || Get(r, 10002) != 200 || Get(r, Key(13005, 100002)) != 99699 || Get(r, Key(13005, 110124)) != 2 {
		t.Fatal("boost expiry/card total/food accounting")
	}
	for i := 1; i <= 301; i++ {
		now = base.Add(time.Duration(i) * time.Second)
		if err = e.SettlePeople(&split); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []int64{Key(13005, 100000), Key(13005, 100002), Key(13005, 110124), 7002, 22002, 10002} {
		if Get(r, key) != Get(&split, key) {
			t.Fatal("settlement batching changed results", key)
		}
	}
	data, _ = json.Marshal(r)
	var reloaded storage.Role
	if err = json.Unmarshal(data, &reloaded); err != nil {
		t.Fatal(err)
	}
	if err = e.SettlePeople(&reloaded); err != nil || Get(&reloaded, Key(13005, 100000)) != 3201 {
		t.Fatal("duplicate settlement after reload", err)
	}
	now = now.Add(time.Hour)
	if err = e.PrepareOffline(&reloaded); err != nil {
		t.Fatal(err)
	}
	if err = e.SettlePeople(&reloaded); err != nil || Get(&reloaded, Key(13005, 100000)) != 3201 {
		t.Fatal("reconnect spent offline food/cards", err)
	}
	now = base
	limited := makeRole(205)
	if err = e.SetAutoPeople(limited, false, true); err != nil {
		t.Fatal(err)
	}
	if err = e.UseSummonCard(limited, 1); err != nil {
		t.Fatal(err)
	}
	if err = e.UsePeopleAdd(limited); err != nil {
		t.Fatal(err)
	}
	now = base.Add(24 * time.Hour)
	if err = e.SettlePeople(limited); err != nil {
		t.Fatal(err)
	}
	if Get(limited, Key(13005, 100000)) != 205 || Get(limited, 7002) != 5 || Get(limited, 22002) != 1 || Get(limited, Key(13005, 100002)) != 99999 {
		t.Fatal("capacity lost queued population or overcharged food")
	}
	now = base
	auto := makeRole(450)
	if err = e.SetAutoPeople(auto, true, true); err != nil {
		t.Fatal(err)
	}
	now = base.Add(24 * time.Hour)
	if err = e.SettlePeople(auto); err != nil {
		t.Fatal(err)
	}
	if Get(auto, Key(13005, 100000)) != 450 || Get(auto, 7002) != 150 || Get(auto, Key(13005, 110124)) != 0 {
		t.Fatal("automatic refill queue")
	}
	now = base
	poor := makeRole(10000)
	poor.Set(Key(13005, 100002), 3)
	if err = e.SetAutoPeople(poor, false, true); err != nil {
		t.Fatal(err)
	}
	now = base.Add(1000 * 24 * time.Hour)
	if err = e.SettlePeople(poor); err != nil {
		t.Fatal(err)
	}
	if Get(poor, Key(13005, 100000)) != 3 || Get(poor, Key(13005, 100002)) != 0 {
		t.Fatal("food exhaustion")
	}
}
