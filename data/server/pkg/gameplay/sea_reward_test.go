package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

// Enumerate the table rather than hoping weighted draws exercise rare cargo.
func TestEverySeaRewardCanBeGrantedAndAccumulated(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, row := range cfg.Tables["SeaTradeReward"] {
		r := &storage.Role{Attributes: map[string]any{}}
		id, n := row.N("type"), row.N("num")
		for count := int64(1); count <= 2; count++ {
			a := NewAward()
			if err := e.Grant(r, a, id, n); err != nil {
				t.Fatalf("reward row %d item %d: %v", row.N("tid"), id, err)
			}
			if len(a.IDs) != 1 || a.IDs[0] != Key(13005, id) || a.Counts[0] != n || Get(r, Key(13005, id)) != n*count {
				t.Fatalf("reward row %d lost/replaced/unpacked cargo", row.N("tid"))
			}
		}
	}
	// This fix is not blanket authorization for timed/unique unlock items.
	for _, id := range []int64{119001, 103000} {
		if err := e.Grant(&storage.Role{Attributes: map[string]any{}}, NewAward(), id, 1); !IsRefusal(err) {
			t.Fatal("unverified special item accepted", id, err)
		}
	}
}
