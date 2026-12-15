package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestGreatNationSettlementAt22AndExactlyOnce(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 13, 59, 59, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 8019), 1)
	e.GreatDaily(r)
	r.Set(2323, 100)
	e.GreatDaily(r)
	if Get(r, 11323) != 0 {
		t.Fatal("settled before 22")
	}
	now = now.Add(time.Second)
	e.GreatDaily(r)
	if Get(r, 11323) != 1 || Get(r, 7323) != 1 || Get(r, 8323) != 1 || Get(r, 3323) != now.Unix() {
		t.Fatal("22 settlement absent")
	}
	for i := 0; i < 3; i++ {
		e.GreatDaily(r)
	}
	if Get(r, 7323) != 1 {
		t.Fatal("settled repeatedly")
	}
	now = now.Add(2 * time.Hour)
	e.GreatDaily(r)
	if Get(r, 2323) != 0 || Get(r, 7323) != 1 {
		t.Fatal("midnight repeated prior settlement")
	}
	r.Set(2323, 110)
	now = now.Add(22 * time.Hour)
	e.GreatDaily(r)
	if Get(r, 7323) != 2 || Get(r, 8323) != 2 {
		t.Fatal("consecutive settlement incorrect")
	}
	now = now.Add(3 * 24 * time.Hour)
	e.GreatDaily(r)
	if Get(r, 7323) != 2 || Get(r, 8323) != 0 {
		t.Fatal("offline gap awarded win or retained streak")
	}
}
