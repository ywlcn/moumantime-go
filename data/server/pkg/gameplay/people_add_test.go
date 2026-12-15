package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestPeopleAddPriceDurationRecruitmentAndReset(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	makeRole := func() *storage.Role {
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(5002, 10000)
		r.Set(Key(13005, 101000), 1100)
		r.Set(Key(13005, 100002), 10000000)
		return r
	}
	r, normal := makeRole(), makeRole()
	if err = e.UsePeopleAdd(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 13002) != 1 || e.PeopleAddRemaining(r) != 300 || Get(r, Key(13005, 101000)) != 1100 {
		t.Fatal("free first use")
	}
	if err = e.Summon(normal, 1); err != nil {
		t.Fatal(err)
	}
	if err = e.Summon(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100000)) != 10 || Get(normal, Key(13005, 100000)) != 1 || Get(r, Key(13005, 100002)) != Get(normal, Key(13005, 100002)) {
		t.Fatal("tenfold gain must retain base food cost")
	}
	now = now.Add(time.Minute)
	if err = e.UsePeopleAdd(r); err != nil {
		t.Fatal(err)
	}
	if e.PeopleAddRemaining(r) != 540 || Get(r, Key(13005, 101000)) != 1000 {
		t.Fatal("extend remaining time")
	}
	for i := 0; i < 3; i++ {
		if err = e.UsePeopleAdd(r); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, Key(13005, 101000)) != 0 || !IsRefusal(e.UsePeopleAdd(r)) {
		t.Fatal("five-use cap and exact price")
	}
	now = now.Add(24 * time.Hour)
	e.PeopleAddDaily(r)
	if Get(r, 13002) != 0 || e.PeopleAddRemaining(r) != 0 {
		t.Fatal("daily reset and expiry")
	}
	if err = e.UsePeopleAdd(r); err != nil {
		t.Fatal(err)
	}
	if !IsRefusal(e.UsePeopleAdd(r)) || Get(r, 13002) != 1 || e.PeopleAddRemaining(r) != 300 {
		t.Fatal("insufficient funds must not consume duration/count")
	}
	r.Set(Key(13005, 100000), 9998)
	if err = e.Summon(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100000)) != 10000 {
		t.Fatal("capacity clipping")
	}
}
