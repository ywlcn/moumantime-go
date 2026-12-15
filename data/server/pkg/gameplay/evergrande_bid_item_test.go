package gameplay

import (
	"encoding/json"
	"errors"
	"shiguang/pkg/storage"
	"sync"
	"testing"
)

func evergrandeBidItemFixture(t *testing.T) (*Engine, map[string]func() *storage.Role) {
	e, initial := evergrandeBidQueryFixture(t, "bid-item")
	old := initial["bid-item/world"]
	initial["bid-item/world"] = func() *storage.Role {
		r := old()
		q, _ := EvergrandeBoundBidQueryRules(r)
		_ = writePrivate(r, "evergrande:rules:865", EvergrandeHostingRules{ActivityID: 865, Begin: q.Begin, End: q.End, Limit: 1})
		_ = writePrivate(r, "evergrande:bid-item-rules:865", EvergrandeBidItemRules{Begin: q.Begin, End: q.End, Item: 156107})
		return r
	}
	return e, initial
}

func TestEvergrandeBidItemBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name            string
		count, expected int64
		change          func(*storage.Role, *storage.Role)
	}{
		{"same day", 2, 4, nil},
		{"daily refill", 2, 5, func(w, r *storage.Role) { r.Set(5181, 0) }},
		{"fund refill", 2, 7, func(w, r *storage.Role) { r.Set(5181, 0); r.Set(Key(21063, 123), 1) }},
		{"excess retained", 2, 12, func(w, r *storage.Role) { r.Set(5181, 0); r.Set(4181, 10) }},
		{"zero", 0, -1, nil}, {"negative", -1, -1, nil},
		{"insufficient", 3, -1, func(w, r *storage.Role) { r.Set(Key(13005, 156107), 2) }},
		{"future timestamp", 1, -1, func(w, r *storage.Role) { r.Set(5181, 9007199254740991) }},
		{"overflow", 1, -1, func(w, r *storage.Role) { r.Set(4181, 9007199254740991) }},
		{"old activity", 1, -1, func(w, r *storage.Role) { r.Set(1181, 1) }},
		{"missing item binding", 1, -1, func(w, r *storage.Role) { delete(w.Data, "evergrande:bid-item-rules:865") }},
		{"unknown period", 1, -1, func(w, r *storage.Role) { delete(r.Data, "evergrande:bid-progress:865") }},
		{"locked", 1, -1, func(w, r *storage.Role) { r.Set(Key(2004, 6000), 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, initial := evergrandeBidItemFixture(t)
			w, u, r := initial["bid-item/world"](), initial["bid-item/unions"](), initial["bid-item/member-1"]()
			r.Set(Key(13005, 156107), 10)
			if tc.change != nil {
				tc.change(w, r)
			}
			before, _ := json.Marshal(r)
			_, err := e.EvergrandeUseBidCountItem(w, u, r, tc.count)
			if tc.expected < 0 {
				after, _ := json.Marshal(r)
				if !IsRefusal(err) || string(before) != string(after) {
					t.Fatalf("refusal mutated: %v", err)
				}
				return
			}
			if err != nil || Get(r, 4181) != tc.expected || Get(r, Key(13005, 156107)) != 10-tc.count || Get(r, 5181) != e.Sec() {
				t.Fatalf("count/inventory/time mismatch: %v", err)
			}
		})
	}
}

func TestEvergrandeBidItemConcurrentRollbackAndReopen(t *testing.T) {
	e, initial := evergrandeBidItemFixture(t)
	old := initial["bid-item/member-1"]
	initial["bid-item/member-1"] = func() *storage.Role { r := old(); r.Set(Key(13005, 156107), 1); return r }
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	call := func(fail bool) error {
		_, er := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			_, er := e.EvergrandeUseBidCountItem(rs["bid-item/world"], rs["bid-item/unions"], rs["bid-item/member-1"], 1)
			if er != nil {
				return er
			}
			if fail {
				return errors.New("injected post-debit abort")
			}
			return nil
		})
		return er
	}
	if call(true) == nil {
		t.Fatal("fault accepted")
	}
	results := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- call(false) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for er := range results {
		if er == nil {
			success++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if success != 1 {
		t.Fatalf("success count %d", success)
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.LoadOrCreate("bid-item/member-1", initial["bid-item/member-1"])
	if err != nil || Get(r, 4181) != 3 || Get(r, Key(13005, 156107)) != 0 {
		t.Fatalf("persisted values: %v", err)
	}
}
