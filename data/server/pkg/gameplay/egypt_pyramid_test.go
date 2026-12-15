package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/storage"
	"testing"
)

func egyptPyramidRole() *storage.Role {
	r := egyptTestRole()
	r.Set(1113, 207)
	r.Set(10113, 21)
	r.Set(Key(20113, 812), 1)
	r.Set(Key(20113, 813), 1)
	r.Set(Key(2004, 2043), 1)
	r.Set(Key(13005, 110206), 1000)
	return r
}

func TestEgyptPyramidBuildClaimBlessingAndRealGiantEffects(t *testing.T) {
	e, _ := egyptTestEngine(t)
	r := egyptPyramidRole()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range [][2]int64{{2, 1}, {1, 2}, {1, 0}, {1, -1}, {1, 9223372036854775807}} {
		if err := e.BuildEgyptPyramid(r, q[0], q[1]); !IsRefusal(err) {
			t.Fatal("illegal pyramid build", q, err)
		}
	}
	if err := e.LevelEgyptPyramidPray(r); !IsRefusal(err) {
		t.Fatal("unearned blessing", err)
	}
	if _, err := e.ClaimEgyptPyramidAward(r, []int64{1}); !IsRefusal(err) {
		t.Fatal("unearned chest", err)
	}
	var giant int64
	for _, row := range e.Config.Tables["Giant"] {
		if row.N("soldier_type") == 1 {
			giant = row.N("tid")
			break
		}
	}
	if giant == 0 {
		t.Fatal("no real type-one giant")
	}
	before, err := e.combatGiant(r, giant, 1)
	must(err)
	for i := 0; i < 10; i++ {
		must(e.BuildEgyptPyramid(r, 1, 1))
	}
	if Get(r, Key(13005, 110206)) != 990 || Get(r, Key(6005, 110206)) != 10 || Get(r, Key(7113, 1)) != 10 {
		t.Fatal("stone inventory or build count")
	}
	a, err := e.ClaimEgyptPyramidAward(r, []int64{1})
	must(err)
	if len(a.IDs) != 1 || Get(r, Key(13005, 101000)) != 10 {
		t.Fatal("pyramid award", a)
	}
	a, err = e.ClaimEgyptPyramidAward(r, []int64{1})
	must(err)
	if len(a.IDs) != 0 {
		t.Fatal("pyramid award replay")
	}
	if _, err = e.ClaimEgyptPyramidAward(r, []int64{1, 1}); !IsRefusal(err) {
		t.Fatal("duplicate award entries", err)
	}
	must(e.LevelEgyptPyramidPray(r))
	after, err := e.combatGiant(r, giant, 1)
	must(err)
	if Get(r, 43113) != 1 || after.Attack <= before.Attack || after.HP <= before.HP {
		t.Fatal("blessing only cosmetic", before, after)
	}
	got := map[[2]int64]int64{}
	must(e.EgyptEffects(r, func(effect, arg, value int64) error { got[[2]int64{effect, arg}] += value; return nil }))
	if got[[2]int64{1013, 1}] != 50 || got[[2]int64{1113, 1}] != 50 {
		t.Fatal("precise original blessing skill missing", got)
	}
	if err = e.LevelEgyptPyramidPray(r); !IsRefusal(err) {
		t.Fatal("replayed blessing without next progress", err)
	}
	encoded, err := json.Marshal(r)
	must(err)
	var loaded storage.Role
	must(json.Unmarshal(encoded, &loaded))
	must(e.EgyptSync(&loaded))
	reopened, err := json.Marshal(&loaded)
	must(err)
	if !reflect.DeepEqual(encoded, reopened) {
		t.Fatal("pyramid reopen duplicated effect, award or build")
	}
}

func TestEgyptPyramidBatchFloorAutoSpendAwardsAndBlessings(t *testing.T) {
	e, _ := egyptTestEngine(t)
	r := egyptPyramidRole()
	r.Set(Key(7113, 1), 91)
	r.Set(Key(7113, 2), 9)
	if err := e.BuildEgyptPyramid(r, 2, 41); !IsRefusal(err) {
		t.Fatal("batch crossed actual square floor", err)
	}
	if err := e.BuildEgyptPyramid(r, 2, 40); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(7113, 2)) != 49 || EgyptPyramidFloorRemaining(140, 49) != 36 {
		t.Fatal("pyramid floor boundary")
	}
	if _, err := e.AutoBuildEgyptPyramid(r); !IsRefusal(err) {
		t.Fatal("automatic pyramid ignored area prerequisite", err)
	}
	r.Set(Key(3120, 4), true)
	r.Set(34113, (e.Sec()+28800)/86400)
	if _, err := e.AutoBuildEgyptPyramid(r); !IsRefusal(err) {
		t.Fatal("automatic pyramid ignored unlock age", err)
	}
	r.Set(34113, (e.Sec()+28800)/86400-8)
	r.Set(Key(13005, 110206), 500)
	out, err := e.AutoBuildEgyptPyramid(r)
	if err != nil {
		t.Fatal(err)
	}
	if out.ConsumedStoneCount != 500 || Get(r, Key(13005, 110206)) != 0 || out.StartPyramidTid != 2 || out.StartPyramidLv != 49 || out.EndPyramidTid != 4 || out.EndPyramidLv != 205 || out.BlessAfterLv <= 0 || len(out.AwardData.IDs) == 0 {
		t.Fatal("automatic pyramid actual result", out)
	}
	if e.egyptPyramidTotal(r) != 640 {
		t.Fatal("automatic build block conservation")
	}
	before, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.AutoBuildEgyptPyramid(r)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if again.ConsumedStoneCount != 0 || len(again.AwardData.IDs) != 0 || !reflect.DeepEqual(before, after) {
		t.Fatal("automatic pyramid zero-stock replay mutated assets or rewards")
	}
}
