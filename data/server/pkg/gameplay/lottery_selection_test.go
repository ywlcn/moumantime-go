package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLotterySelectionPublishedPoolAndPersistence(t *testing.T) {
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Now: func() time.Time { return now }}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	maker := func() *storage.Role {
		r := &storage.Role{ID: 30121, Account: "lottery-select", Attributes: map[string]any{}}
		r.Set(1061, 17)
		r.Set(Key(2004, 5150), true)
		r.Set(Key(13005, 101000), 7)
		return r
	}
	r, err := s.LoadOrCreate("lottery-select", maker)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	for _, bad := range [][2]int64{{817, 1}, {817, 0}, {817, -1}, {999, 8}} {
		if _, err := e.LotterySelectType(r, bad[0], bad[1]); !IsRefusal(err) {
			t.Fatalf("accepted %v: %v", bad, err)
		}
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal mutated role")
	}
	_, err = s.Transaction("lottery-select", maker, func(r *storage.Role) error {
		_, err := e.LotterySelectType(r, 817, 8)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err = s.LoadOrCreate("lottery-select", maker)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := readPrivate[int64](r, "lottery:selected:817")
	if err != nil || selected != 8 || Get(r, Key(13005, 101000)) != 7 {
		t.Fatalf("selection/assets not preserved: %d %v", selected, err)
	}
	now = time.Date(2026, 10, 25, 2, 0, 0, 0, time.UTC)
	if _, err := e.LotterySelectType(r, 817, 8); !IsRefusal(err) {
		t.Fatal("settlement selection accepted", err)
	}
}
