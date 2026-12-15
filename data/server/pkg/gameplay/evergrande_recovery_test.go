package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLocalEvergrandeRecoveryClock(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1792404000)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	r := &storage.Role{ID: 1, Attributes: map[string]any{}}
	if !IsRefusal(e.LocalEvergrandeRecoverItem(r)) {
		t.Fatal("locked recovery accepted")
	}
	r.Set(Key(2004, 6000), 1)
	recover := func(want int64) {
		t.Helper()
		if err := e.LocalEvergrandeRecoverItem(r); err != nil {
			t.Fatal(err)
		}
		if got := Get(r, Key(13005, 156102)); got != want {
			t.Fatalf("energy=%d want=%d", got, want)
		}
	}
	recover(0) // No free entry grant from the generic item endpoint.
	now += 899
	recover(0)
	now++
	recover(1)
	recover(1)
	now += 900 * 100
	recover(30)
	now += 900 * 100
	recover(30) // Full energy cannot bank regeneration.
	if err = Spend(r, 156102, 1); err != nil {
		t.Fatal(err)
	}
	recover(29)
	now += 899
	recover(29)
	now++
	recover(30)
	r.Set(Key(13005, 156102), 35)
	recover(35) // Preserve legitimately over-cap stock.
	anchor := Get(r, Key(4005, 156102))
	r.Set(Key(13005, 156102), 29)
	now -= 100
	recover(29)
	if Get(r, Key(4005, 156102)) != anchor {
		t.Fatal("backward clock rewound anchor")
	}
}
