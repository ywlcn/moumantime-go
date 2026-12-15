package gameplay

import "testing"

func TestFormationRejectsConsumedStrategyLevel(t *testing.T) {
	e := ployTestEngine(t)
	r := ployTestRole()
	const id int64 = 123000
	r.Set(Key(16122, id), 3)
	if err := writePrivate(r, PloyKey, ployInventory{id: {1: 1, 3: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetFormationPetPloy(r, nil, nil, []int64{id}, []int64{3}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetFormationPetPloy(r, nil, nil, []int64{id}, []int64{2}); err == nil {
		t.Fatal("consumed level must not be equipped from a stale preset")
	}
	if Get(r, Key(2122, 1)) != 3 || Get(r, Key(3122, 1)) != id {
		t.Fatal("refused preset changed the active strategy")
	}
}
