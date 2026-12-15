package gameplay

import (
	"encoding/json"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBlessFreeLimitLevelDecayAndProduction(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	if e.AdBless(r) == nil {
		t.Fatal("locked blessing accepted")
	}
	r.Set(Key(2004, 961), 1)
	e.BlessSync(r)
	if Get(r, 7067) != 1 || Get(r, 17067) != 10 || Get(r, 16067) != 20 {
		t.Fatal("blessing bootstrap missing")
	}
	for i := 0; i < 5; i++ {
		if err = e.AdBless(r); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, 4067) != 5 || Get(r, 7067) != 2 || Get(r, 1067) != 5 || Get(r, 5067) != now+18000 {
		t.Fatal("blessing progression incorrect", r.Attributes)
	}
	before, _ := json.Marshal(r)
	if e.AdBless(r) == nil {
		t.Fatal("daily cap bypassed")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refused blessing mutated state")
	}
	r.Set(Key(3020, 402), 1)
	r.Set(Key(2020, 402), 1)
	r.Set(Key(4020, 402), 10)
	r.Set(Key(1012, 212), 1)
	r.Set(5020, now)
	p0, err := e.productionPropsAt(r, 402, now+18000)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := e.productionPropsAt(r, 402, now)
	if err != nil || p1[213] <= p0[213] {
		t.Fatal("blessing did not boost production", p0, p1, err)
	}
	var expected int64
	for hour := int64(0); hour < 6; hour++ {
		p, err := e.productionPropsAt(r, 402, now+hour*3600)
		if err != nil {
			t.Fatal(err)
		}
		expected += int64(math.Floor(p[213]*1000)) * 3600
	}
	encoded, _ := json.Marshal(r)
	var offline storage.Role
	if err = json.Unmarshal(encoded, &offline); err != nil {
		t.Fatal(err)
	}
	start := now
	now += 21600
	pOffline, err := e.productionProps(&offline, 402)
	if err != nil {
		t.Fatal(err)
	}
	capDuration := min(int64(21600), int64(pOffline[9905]))
	if capDuration <= 0 {
		t.Fatal("offline fixture has no capacity")
	}
	var expectedOffline int64
	for second := int64(0); second < capDuration; second += 3600 {
		p, err := e.productionPropsAt(&offline, 402, start+second)
		if err != nil {
			t.Fatal(err)
		}
		expectedOffline += int64(math.Floor(p[213]*1000)) * min(int64(3600), capDuration-second)
	}
	if err = e.PrepareOffline(&offline); err != nil {
		t.Fatal(err)
	}
	if state(&offline)["offline:pending:100001"] != expectedOffline/1000 {
		t.Fatal("offline blessing decay lost", state(&offline), expectedOffline)
	}
	item := cfg.Get("Build", 402).N("res_tid")
	old := Get(r, Key(13005, item))
	if err = e.SettleProduction(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, item))-old != expected/1000 {
		t.Fatal("decaying production settlement incorrect")
	}
	if err = e.SettleProduction(r); err != nil || Get(r, Key(13005, item))-old != expected/1000 {
		t.Fatal("duplicate settlement")
	}
	b, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if Get(&restored, 7067) != 2 || Get(&restored, 1067) != 5 {
		t.Fatal("progress lost on reload")
	}
	now += 86400
	e.BlessSync(&restored)
	if Get(&restored, 4067) != 0 || e.blessCountAt(&restored, now) != 0 {
		t.Fatal("daily reset or expiration failed")
	}
}
