package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSchoolBulkMatchesShortAcceleration(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	base := &storage.Role{ID: 10000000031, Account: "acc:school", Attributes: map[string]any{}}
	base.Set(Key(2004, 3101), 1)
	base.Set(Key(1112, 701), 1)
	base.Set(Key(1112, 702), 1)
	base.Set(Key(13005, 110200), 4000)
	base.Set(Key(1022, 102033), 1)
	base.Set(Key(26112, 1), 1)
	if err = e.SchoolGrowthSync(base); err != nil {
		t.Fatal(err)
	}
	if err = e.SchoolProductionSync(base); err != nil {
		t.Fatal(err)
	}
	_, props, err := e.schoolSource(base)
	if err != nil {
		t.Fatal(err)
	}
	count := int64(30)
	if props.SummonCD > 0 && count*60000/props.SummonCD > 300 {
		count = max(2, 300*props.SummonCD/60000)
	}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	run := func(limit int64) (int64, int64) {
		t.Helper()
		r := &storage.Role{}
		if err := json.Unmarshal(raw, r); err != nil {
			t.Fatal(err)
		}
		schoolSummonLoopLimit = limit
		out, err := e.SchoolItemSettle(r, count)
		if err != nil {
			t.Fatal(limit, err)
		}
		if Get(r, Key(13005, 110200)) != 4000-count || Get(r, 22112) != count || out.Money <= 0 {
			t.Fatalf("limit %d count %d left %d used %d money %d", limit, count, Get(r, Key(13005, 110200)), Get(r, 22112), out.Money)
		}
		return out.Money, Get(r, 25112)
	}
	defer func() { schoolSummonLoopLimit = 2000 }()
	loopMoney, loopStudents := run(1000000)
	bulkMoney, bulkStudents := run(0)
	if loopMoney != bulkMoney || loopStudents != bulkStudents {
		t.Fatalf("count %d cd %d loop money %d students %d bulk money %d students %d", count, props.SummonCD, loopMoney, loopStudents, bulkMoney, bulkStudents)
	}
}

func TestSchoolSummonSharesMatchesEachWave(t *testing.T) {
	cases := [][4]int64{
		{0, 1, 3, 1},
		{1, 10, 4, 1},
		{2, 7, 3, 5},
		{0, 100, 6, 2},
		{5, 40, 6, 8},
	}
	for _, tc := range cases {
		cursor, waves, n, count := tc[0], tc[1], tc[2], tc[3]
		got, cur := schoolSummonShares(cursor, waves, count, n)
		brute := make([]int64, n)
		c := cursor
		for w := int64(0); w < waves; w++ {
			shares := make([]int64, n)
			for i := range shares {
				shares[i] = count / n
			}
			for i := int64(0); i < count%n; i++ {
				shares[(c+i)%n]++
			}
			c = (c + count) % n
			for i := range brute {
				brute[i] += shares[i]
			}
		}
		if c != cur {
			t.Fatalf("cursor %v got %d want %d", tc, cur, c)
		}
		for i := range brute {
			if got[i] != brute[i] {
				t.Fatalf("%v school %d got %d want %d (%v)", tc, i, got[i], brute[i], got)
			}
		}
	}
}
