package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSchoolTrialActualRatesExpireWithoutRetroactiveLoss(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 3101), true)
	r.Set(Key(1112, 701), true)
	r.Set(Key(1112, 702), true)
	if err = e.SchoolGrowthSync(r); err != nil {
		t.Fatal(err)
	}
	base, err := e.SchoolEconomy(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.SchoolActiveLimit(r); err != nil {
		t.Fatal(err)
	}
	expiry := Get(r, Key(1096, 3))
	if expiry != now+600 {
		t.Fatal(expiry)
	}
	boosted, err := e.SchoolEconomy(r)
	if err != nil {
		t.Fatal(err)
	}
	if boosted.SummonCD != base.SummonCD*900/1000 || boosted.Values[702][-1] != base.Values[702][-1]*900/1000 {
		t.Fatal("trial actual rates", base, boosted)
	}
	if err = e.SchoolActiveLimit(r); err == nil || Get(r, Key(1096, 3)) != expiry {
		t.Fatal("trial duplicate extended")
	}
	p, err := e.schoolProduction(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.schoolEnqueue(r, p, boosted, 30, now*1000); err != nil {
		t.Fatal(err)
	}
	if err = e.schoolProjectProduction(r, p, boosted); err != nil {
		t.Fatal(err)
	}
	now += 660
	if err = e.SchoolProductionSync(r); err != nil {
		t.Fatal(err)
	}
	after, err := e.SchoolEconomy(r)
	if err != nil {
		t.Fatal(err)
	}
	if after.SummonCD != base.SummonCD || after.Values[702][-1] != base.Values[702][-1] {
		t.Fatal("trial did not expire")
	}
	if Get(r, Key(17112, 702)) != 12 {
		t.Fatal("cross-expiry old-rate settlement", Get(r, Key(17112, 702)))
	}
}
