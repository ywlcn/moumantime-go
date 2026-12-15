package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestSchoolPowerSourcesAndReaderEligibility(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(26112, 1), 1)
	if v, err := e.schoolPower(r); err != nil || v != 0 {
		t.Fatal("locked school power", v, err)
	}
	r.Set(Key(2004, 3101), 1)
	r.Set(Key(2112, 701), 1)
	r.Set(Key(3112, 1001), 2)
	r.Set(Key(27112, 1), 3)
	// Original star0=391000, step701/1=80000, book1=50000,
	// child1001 level2=2, officer1 count3=3.
	if v, err := e.schoolPower(r); err != nil || v != 521005 {
		t.Fatal("school source total", v, err)
	}
	r.Set(Key(27112, 1), int64(9007199254740991))
	if _, err := e.schoolPower(r); err == nil {
		t.Fatal("power overflow accepted")
	}
	r.Set(Key(1022, 102006), 1) // Matches books 1 and 2.
	for _, id := range []int64{1, 2} {
		ids := e.schoolBookReaders(r, cfg.Get("SchoolBook", id))
		if len(ids) != 1 || ids[0] != 102006 {
			t.Fatal("eligible reader", id, ids)
		}
	}
	r.Set(Key(1022, 102006), 0)
	r.Set(Key(1022, 102001), 1) // Does not match book 1.
	if ids := e.schoolBookReaders(r, cfg.Get("SchoolBook", 1)); len(ids) != 0 {
		t.Fatal("incompatible reader", ids)
	}
	// The original UI loops readAllBook; a bounded response must make progress
	// without discarding the books left for its next request.
	r = &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 3101), 1)
	r.Set(Key(2004, 3106), 1)
	r.Set(Key(1022, 102006), 1)
	r.Set(Key(26112, 1), 1)
	r.Set(Key(33112, 1), 10001)
	first, err := e.ReadSchoolBooks(r, 0, 0, true)
	if err != nil || len(first) != 1 || first[0].CostBookL[0].Count != 10000 || Get(r, Key(33112, 1)) != 1 {
		t.Fatal("first bounded read", first, err)
	}
	last, err := e.ReadSchoolBooks(r, 0, 0, true)
	if err != nil || len(last) != 1 || last[0].CostBookL[0].Count != 1 || Get(r, Key(33112, 1)) != 0 || Get(r, Key(13112, 102006)) != 10001000 {
		t.Fatal("continuation read", last, err)
	}
	empty, err := e.ReadSchoolBooks(r, 0, 0, true)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("empty read must encode as array", empty, err)
	}
}
