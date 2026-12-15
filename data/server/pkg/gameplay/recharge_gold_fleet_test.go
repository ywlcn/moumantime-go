package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestGoldFleetRechargeInventoryLimitAndPersistence(t *testing.T) {
	e := teamPveTestEngine(t)
	r := &storage.Role{ID: 17001, Attributes: map[string]any{}}
	r.Set(Key(2004, 6141), 1)
	r.Set(Key(2004, 6143), 1)
	r.Set(Key(13005, 101035), 2000)
	// A sentinel demonstrates this helper leaves the existing fleet state alone.
	state(r)["sea:gold:count:1"] = 2
	nonce := fmt.Sprintf("%016x%s", e.Sec(), "12345678901234567890123456789012")
	buy := func(seq int64) (any, error) {
		return e.LimitedReceipt(r, nonce, seq, "recharge.tongBaoRecharge", []int64{0, 140003810}, func(clone *storage.Role) (any, error) {
			return e.rechargeGoldFleet(clone)
		})
	}
	award, err := buy(1)
	if err != nil || award == nil {
		t.Fatal("first purchase", award, err)
	}
	for id, want := range map[int64]int64{101035: 1672, 101000: 3280, 171002: 1, 110232: 20, 110124: 500, 110178: 100} {
		if got := Get(r, Key(13005, id)); got != want {
			t.Fatalf("item %d: got %d want %d", id, got, want)
		}
	}
	if state(r)["sea:gold:count:1"] != 2 || Get(r, 1015) != 0 || Get(r, 9015) != 0 {
		t.Fatal("helper changed fleet counter or recharge credit")
	}
	before, _ := json.Marshal(r)
	if _, err = buy(1); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("replayed receipt changed inventory")
	}
	var loaded storage.Role
	if err = json.Unmarshal(after, &loaded); err != nil {
		t.Fatal(err)
	}
	r = &loaded
	for seq := int64(2); seq <= 3; seq++ {
		if _, err = buy(seq); err != nil {
			t.Fatal(err)
		}
	}
	before, _ = json.Marshal(r)
	if _, err = buy(4); !IsRefusal(err) {
		t.Fatal("fourth daily purchase accepted", err)
	}
	after, _ = json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("limit refusal mutated role")
	}
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now+86400, 0) }
	if _, err = buy(4); err != nil {
		t.Fatal("next-day purchase", err)
	}
	p, err := readPrivate[goldFleetRechargeProgress](r, goldFleetRechargeKey)
	if err != nil || p.Count != 1 || Get(r, Key(13005, 171002)) != 4 || state(r)["sea:gold:count:1"] != 2 {
		t.Fatal("daily reset/inventory/fleet independence", p, err)
	}
}

func TestGoldFleetRechargeRefusalsDoNotMutate(t *testing.T) {
	for _, scenario := range []string{"locked", "poor", "invalid-price", "reward-failure"} {
		t.Run(scenario, func(t *testing.T) {
			e := teamPveTestEngine(t)
			r := &storage.Role{ID: 17002, Attributes: map[string]any{}}
			r.Set(Key(2004, 6141), 1)
			r.Set(Key(2004, 6143), 1)
			r.Set(Key(13005, 101035), 1000)
			switch scenario {
			case "locked":
				r.Set(Key(2004, 6143), 0)
			case "poor":
				r.Set(Key(13005, 101035), 327)
			case "invalid-price":
				e.Config.Get("MallConfig", 140003810)["price"] = int64(18)
			case "reward-failure":
				e.Config.Get("Item", 171002)["duration_time"] = int64(1)
			}
			before, _ := json.Marshal(r)
			nonce := fmt.Sprintf("%016x%s", e.Sec(), "12345678901234567890123456789012")
			_, err := e.LimitedReceipt(r, nonce, 1, "recharge.tongBaoRecharge", []int64{0, 140003810}, func(clone *storage.Role) (any, error) {
				return e.rechargeGoldFleet(clone)
			})
			if !IsRefusal(err) {
				t.Fatal("expected refusal", err)
			}
			after, _ := json.Marshal(r)
			if string(before) != string(after) {
				t.Fatal("refusal mutated original role")
			}
		})
	}
}
