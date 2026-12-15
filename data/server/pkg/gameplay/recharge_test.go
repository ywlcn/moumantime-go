package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTongBaoRecharge(t *testing.T) {
	e := teamPveTestEngine(t)
	r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
	if err := e.Grant(r, NewAward(), 101035, 100); err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%s", e.Sec(), "12345678901234567890123456789012")
	buy := func(seq, activity, mall int64) error {
		_, err := e.TongBaoRecharge(r, activity, mall, nonce, seq)
		return err
	}
	if err := buy(1, 0, 100000000); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101035)) != 94 || Get(r, Key(13005, 101000)) != 120 || Get(r, 1015) != 6 {
		t.Fatal("first charge", r.Attributes)
	}
	before, _ := json.Marshal(r)
	if err := buy(1, 0, 100000000); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("duplicate changed state")
	}
	for _, v := range [][3]int64{{1, 0, 100000001}, {2, 847, 100000000}, {2, 0, 100000006}, {2, 0, 999}, {0, 0, 100000000}} {
		if err := buy(v[0], v[1], v[2]); !IsRefusal(err) {
			t.Fatal("expected refusal", v, err)
		}
		after, _ = json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal("refusal changed state", v)
		}
	}
	// Persist and rehydrate before the next legitimate purchase.
	var loaded storage.Role
	if err := json.Unmarshal(before, &loaded); err != nil {
		t.Fatal(err)
	}
	r = &loaded
	if err := buy(2, 0, 100000000); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101035)) != 88 || Get(r, Key(13005, 101000)) != 180 || Get(r, 1015) != 12 {
		t.Fatal("repeat purchase", r.Attributes)
	}
	if err := buy(1, 0, 100000000); !IsRefusal(err) {
		t.Fatal("old sequence", err)
	}
	if Get(r, 9015) != 12 {
		t.Fatal("daily recharge experience")
	}
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now+86400, 0) }
	if err := e.RechargeSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 9015) != 0 || Get(r, 1015) != 12 {
		t.Fatal("day rollover changed lifetime experience")
	}
}
