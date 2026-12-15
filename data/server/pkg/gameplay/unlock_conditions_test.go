package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnlockConditionsSpendLifetimeAndMigration(t *testing.T) {
	const item int64 = 110220
	total := Key(8005, item)
	key := fmt.Sprint(total)
	for _, tc := range []struct {
		name                  string
		legacy, owned, amount int64
		existing              *int64
		want                  int64
	}{
		{"new spend", 0, 20, 3, nil, 3},
		{"legacy seed plus spend", 5000, 20, 3, nil, 5003},
		{"explicit zero authoritative", 5000, 20, 3, func() *int64 { v := int64(0); return &v }(), 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &storage.Role{Attributes: map[string]any{}}
			r.Set(Key(6005, item), tc.legacy)
			r.Set(Key(13005, item), tc.owned)
			if tc.existing != nil {
				r.Set(total, *tc.existing)
			}
			if err := Spend(r, item, tc.amount); err != nil {
				t.Fatal(err)
			}
			if Get(r, total) != tc.want || Get(r, Key(6005, item)) != tc.legacy+tc.amount || Get(r, Key(13005, item)) != tc.owned-tc.amount {
				t.Fatal("deduction/counters diverged", r.Attributes)
			}
			if err := Spend(r, item, 1); err != nil {
				t.Fatal(err)
			}
			if Get(r, total) != tc.want+1 {
				t.Fatal("legacy migration repeated")
			}
		})
	}
	for _, amount := range []int64{6, -1, 0} {
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(Key(6005, item), 5000)
		r.Set(Key(13005, item), 5)
		before, _ := json.Marshal(r.Attributes)
		err := Spend(r, item, amount)
		if amount != 0 && !IsRefusal(err) {
			t.Fatalf("invalid spend %d not refused: %v", amount, err)
		}
		if amount == 0 && err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(r.Attributes)
		if string(before) != string(after) {
			t.Fatalf("refused/zero spend %d mutated role", amount)
		}
		if _, exists := r.Attributes[key]; exists {
			t.Fatal("refused/zero spend created lifetime counter")
		}
	}
}

func TestUnlockConditionsSyncCostMigrationAnd942943(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	const item int64 = 110220
	for _, zeroExists := range []bool{false, true} {
		t.Run(fmt.Sprint("explicit-zero-", zeroExists), func(t *testing.T) {
			r := &storage.Role{ID: 943, Account: "cost-migration-test", Attributes: map[string]any{}}
			r.Set(5001, 1)
			r.Set(5020, now)
			r.Set(3061, now-365*86400)
			r.Set(Key(6005, item), 5000)
			if zeroExists {
				r.Set(Key(8005, item), 0)
			}
			if err := e.Sync(r); err != nil {
				t.Fatal(err)
			}
			wantTotal, wantUnlock := int64(5000), int64(1)
			if zeroExists {
				wantTotal, wantUnlock = 0, 0
			}
			if Get(r, Key(8005, item)) != wantTotal || Get(r, Key(2004, 943)) != wantUnlock || Get(r, Key(2004, 942)) != 0 {
				t.Fatalf("wrong migration/original thresholds: total=%d 943=%d 942=%d", Get(r, Key(8005, item)), Get(r, Key(2004, 943)), Get(r, Key(2004, 942)))
			}
			stamp := Get(r, Key(4004, 943))
			r.Set(Key(6005, item), 15000)
			now += 60
			if err := e.Sync(r); err != nil {
				t.Fatal(err)
			}
			if Get(r, Key(8005, item)) != wantTotal || Get(r, Key(2004, 942)) != 0 || Get(r, Key(4004, 943)) != stamp {
				t.Fatal("repeated sync overwrote authoritative lifetime/timestamp")
			}
		})
	}
}

func TestUnlockConditionsOriginalValues(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	con := func(kind int64, args ...int64) any {
		a := []any{}
		for _, v := range args {
			a = append(a, v)
		}
		return []any{kind, a}
	}
	cases := []struct {
		name      string
		condition any
		values    map[int64]int64
		want      int64
	}{
		{"30 spent not current or gained", con(30, 10, 101000), map[int64]int64{Key(8005, 101000): 7, Key(6005, 101000): 80, Key(13005, 101000): 90}, 7},
		{"90 actual boss boxes", con(90, 10), map[int64]int64{5111: 9, 4111: 88}, 9},
		{"118 distinct owned pets", con(118, 2), map[int64]int64{}, 2},
		{"195 ploy draws", con(195, 10), map[int64]int64{4122: 8, 3122: 77}, 8},
		{"209 cumulative treasure draws", con(209, 10), map[int64]int64{3143: 11, 4143: 99, 5143: 2}, 11},
		{"295 completed luck claims", con(295, 10), map[int64]int64{12071: 1250, 31071: 250}, 10},
		{"295 negative fractional floor", con(295, 10), map[int64]int64{12071: 99, 31071: 100}, -1},
		{"295 negative exact floor", con(295, 10), map[int64]int64{12071: 100, 31071: 200}, -1},
		{"334 house not furniture", con(334, 3), map[int64]int64{4300: 3, 1300: 90}, 3},
		{"323 mission current counter", con(323, 306), map[int64]int64{1030: 306, 2030: 99}, 306},
		{"336 target wonder boolean", con(336, 2), map[int64]int64{Key(16095, 2): 1, Key(16095, 1): 1}, 1},
		{"336 unrelated wonder does not count", con(336, 2), map[int64]int64{Key(16095, 1): 1, Key(2095, 2): 9, Key(21095, 2): 1}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &storage.Role{Attributes: map[string]any{}}
			for k, v := range tc.values {
				r.Set(k, v)
			}
			if tc.name == "118 distinct owned pets" {
				if len(cfg.Tables["Pet"]) < 2 {
					t.Fatal("production pets missing")
				}
				r.Set(Key(1071, cfg.Tables["Pet"][0].N("tid")), 1)
				r.Set(Key(1071, cfg.Tables["Pet"][1].N("tid")), 7)
				r.Set(Key(1071, 999999999), 1)
				r.Set(12071, 100)
			}
			got, err := e.Value(r, tc.condition)
			if err != nil || got != tc.want {
				t.Fatalf("value=%d want=%d err=%v", got, tc.want, err)
			}
		})
	}
	// 336's argument is the wonder ID, not a numeric target of two.
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(16095, 2), true)
	if ok, err := e.Check(r, con(336, 2), 0); err != nil || !ok {
		t.Fatalf("boolean wonder condition: %v %v", ok, err)
	}
	old := cfg.Constants["PET_LUCK_NEED_NUM"]
	cfg.Constants["PET_LUCK_NEED_NUM"] = int64(0)
	defer func() { cfg.Constants["PET_LUCK_NEED_NUM"] = old }()
	if _, err := e.Value(r, con(295, 1)); err == nil {
		t.Fatal("zero luck divisor accepted")
	}
}

func TestUnlockConditionsOriginal501502503SyncRepair(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	for _, tc := range []struct{ mod, kind, arg, key int64 }{{501, 31, 314, Key(1012, 314)}, {502, 31, 533, Key(1012, 533)}, {503, 323, 306, 1030}} {
		t.Run(fmt.Sprint(tc.mod), func(t *testing.T) {
			kind, args := Args(cfg.Get("Mod", tc.mod)["unlock_con"])
			if kind != tc.kind || len(args) != 1 || gameconfig.Number(args[0]) != tc.arg {
				t.Fatalf("original module %d gate changed", tc.mod)
			}
			r := &storage.Role{ID: tc.mod, Account: "unlock-condition-test", Attributes: map[string]any{}}
			r.Set(5001, 1)
			r.Set(5020, now)
			r.Set(3061, now-365*86400)
			if tc.kind == 323 {
				r.Set(tc.key, 305)
			}
			if err := e.Sync(r); err != nil {
				t.Fatal(err)
			}
			if Get(r, Key(2004, tc.mod)) != 0 {
				t.Fatalf("module %d unlocked below original gate", tc.mod)
			}
			if tc.kind == 323 {
				r.Set(tc.key, 306)
			} else {
				r.Set(tc.key, 1)
			}
			// Existing save with satisfied progression but no module flag reconciles.
			if err := e.Sync(r); err != nil {
				t.Fatal(err)
			}
			stamp := Get(r, Key(4004, tc.mod))
			if Get(r, Key(2004, tc.mod)) != 1 || stamp != now {
				t.Fatalf("old save not repaired: module=%d stamp=%d", tc.mod, stamp)
			}
			now += 60
			if err := e.Sync(r); err != nil {
				t.Fatal(err)
			}
			if Get(r, Key(4004, tc.mod)) != stamp {
				t.Fatal("repeat sync changed original unlock timestamp")
			}
		})
	}
}
