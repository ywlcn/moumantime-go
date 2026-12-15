package gameplay

import "testing"

func TestEgyptStoneAddRealConfiguredTributeAndInventory(t *testing.T) {
	e, _ := egyptTestEngine(t)
	r := egyptTestRole()
	r.Set(Key(13005, 110271), 10)
	if _, err := e.UseEgyptStoneAdd(r, 110271, 1, nil, nil); !IsRefusal(err) {
		t.Fatal("zero production item consumed", err)
	}
	if Get(r, Key(13005, 110271)) != 10 {
		t.Fatal("empty acceleration consumed inventory")
	}
	for _, row := range e.Config.Tables["StoneConfig"] {
		r.Set(Key(5113, row.N("tid")), 1)
	}
	var expected int64
	for _, row := range e.Config.Tables["StoneConfig"] {
		rate, err := e.CurveValue(row.N("count"), 1)
		if err != nil {
			t.Fatal(err)
		}
		expected += 10 * rate * 2 / 100
	}
	if expected <= 0 {
		t.Fatal("zero configured acceleration")
	}
	a, err := e.UseEgyptStoneAdd(r, 110271, 2, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110271)) != 8 || Get(r, Key(6005, 110271)) != 2 || Get(r, Key(13005, 110207)) != expected || len(a.IDs) != 1 || a.Counts[0] != expected {
		t.Fatal("acceleration not actual tribute", a, expected)
	}
	for _, q := range []struct {
		id, n int64
		args  []int64
	}{{110271, 0, nil}, {110271, 100001, nil}, {110272, 1, nil}, {110271, 1, []int64{1}}} {
		if _, err := e.UseEgyptStoneAdd(r, q.id, q.n, q.args, nil); !IsRefusal(err) {
			t.Fatal("invalid acceleration accepted", q, err)
		}
	}
}
