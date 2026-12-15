package gameplay

import (
	"encoding/json"
	"testing"

	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func TestCastSwordSwitchMatePreservesBoardAndEarnedFavor(t *testing.T) {
	e, r := swordFixture(t)
	if err := e.unlockMate(r, 103001); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CastSword(r, "selectMate", gameconfig.Row{"mateId": int64(103000)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CastSword(r, "start", nil); err != nil {
		t.Fatal(err)
	}
	st, _ := e.swordState(r)
	// A controlled board models already-earned favor plus uncollected hearts.
	st.Entity.Paint = [16]swordCell{{Level: 2, Favor: 3}, {Level: 1, Favor: 2}}
	st.Entity.MateFavor, st.Entity.Score, st.Entity.HighScore, st.High = 7, 44, 44, 44
	r.Set(Key(2023, 103000), 7)
	oldFavor, newFavor := Get(r, Key(2023, 103000)), Get(r, Key(2023, 103001))
	if err := writePrivate(r, "cast-sword:v1", st); err != nil {
		t.Fatal(err)
	}
	expected := *st.Entity
	expected.Mate = 103001
	if _, err := e.CastSword(r, "selectMate", gameconfig.Row{"mateId": int64(103001)}); err != nil {
		t.Fatal("active-board selection", err)
	}
	st, _ = e.swordState(r)
	before, _ := json.Marshal(expected)
	after, _ := json.Marshal(st.Entity)
	if string(before) != string(after) || st.Mate != 103001 || Get(r, 2331) != 103001 {
		t.Fatal("switch changed board or left stale mate")
	}
	if Get(r, Key(2023, 103000)) != oldFavor || Get(r, Key(2023, 103001)) != newFavor {
		t.Fatal("switch redistributed earned favor")
	}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Transaction(r.Account, func() *storage.Role { return r }, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	r, err = store.Transaction(r.Account, nil, func(saved *storage.Role) error {
		if err := e.Grant(saved, NewAward(), 129001, 1); err != nil {
			return err
		}
		_, err := e.CastSword(saved, "useItem", gameconfig.Row{"propId": int64(129001), "num": int64(1), "param": "0"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	st, _ = e.swordState(r)
	if st.Entity.Mate != 103001 || st.Entity.MateFavor != 10 || st.Entity.Score != 44 {
		t.Fatal("future hearts or score")
	}
	if Get(r, Key(2023, 103000)) != oldFavor || Get(r, Key(2023, 103001)) != newFavor+3 {
		t.Fatal("future hearts assigned to wrong mate")
	}
	before, _ = json.Marshal(r)
	if _, err := e.CastSword(r, "selectMate", gameconfig.Row{"mateId": int64(103002)}); !IsRefusal(err) {
		t.Fatal("accepted locked mate")
	}
	after, _ = json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("invalid selection mutated board")
	}
}
