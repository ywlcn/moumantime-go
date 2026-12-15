package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestAstrologyTargetVoucherGrantConsumeAndBoundaries(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	const id int64 = 173902
	item := cfg.Get("Item", id)
	if item.N("type") != 4 || item.N("effect") != 0 || item.N("duration_time") != 0 || !item.B("only_get_once") {
		t.Fatal("fixture changed")
	}
	for _, n := range []int64{20, 100} {
		a := NewAward()
		if err = e.Grant(r, a, id, n); err != nil {
			t.Fatal(err)
		}
		if len(a.IDs) != 1 || a.IDs[0] != Key(13005, id) || a.Counts[0] != n {
			t.Fatal("invalid native inventory award", a)
		}
	}
	if Get(r, Key(13005, id)) != 120 || Get(r, Key(2005, id)) != 120 {
		t.Fatal("voucher did not accumulate")
	}
	if err = Spend(r, id, 2); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, id)) != 118 || Get(r, Key(2005, id)) != 120 {
		t.Fatal("spend corrupted earned count")
	}
	a := NewAward()
	if err = e.Grant(r, a, id, 9007199254740991); !IsRefusal(err) {
		t.Fatal("overflow accepted", err)
	}
	if Get(r, Key(13005, id)) != 118 || len(a.IDs) != 0 {
		t.Fatal("failed grant mutated inventory")
	}
	// 103000 is a mate card (type27) and is intentionally grantable.
	for _, bad := range []int64{119001} {
		if err = e.Grant(r, NewAward(), bad, 1); !IsRefusal(err) {
			t.Fatal("unverified special reward accepted", bad, err)
		}
	}
	star := NewAward()
	if err = e.Grant(r, star, 174001, 1); err != nil || Get(r, Key(1320, 174001)) == 0 {
		t.Fatal("astrology star grant", err, star)
	}
	if err = e.Grant(r, NewAward(), 174001, 1); err != nil {
		t.Fatal("duplicate star should absorb", err)
	}
}
