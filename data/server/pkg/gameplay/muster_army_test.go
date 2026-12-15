package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestMusterArmyMatchesAndGravity(t *testing.T) {
	for i := 0; i < 100; i++ {
		board, err := newMusterBoard()
		if err != nil {
			t.Fatal(err)
		}
		if len(musterMatches(board)) != 0 {
			t.Fatal("initial match")
		}
		from, to, matches, ok := musterHint(board)
		if !ok || len(matches) < 3 {
			t.Fatal("invalid hint")
		}
		board[from.Y][from.X], board[to.Y][to.X] = board[to.Y][to.X], board[from.Y][from.X]
		if len(musterMatches(board)) != len(matches) {
			t.Fatal("hint mismatch")
		}
		next, err := musterDrop(board, matches)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range next {
			for _, tile := range row {
				if tile < 1 || tile > 4 {
					t.Fatal("invalid refill")
				}
			}
		}
	}
}
func TestMusterArmyConcurrentRollbackAndConditions(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("muster-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91801, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5022), true)
		return r
	}
	tx := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
	}
	race := func(fn func(*storage.Role) error) {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			s := a
			if i%2 == 1 {
				s = b
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				if er := tx(s, fn); er != nil {
					t.Error(er)
				}
			}()
		}
		wg.Wait()
	}
	race(func(r *storage.Role) error { _, er := e.MusterArmy(r, "enter", nil, nil); return er })
	r, err := a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 135002)) != 120 {
		t.Fatal("initial energy repeated")
	}
	for kind, want := range map[int64]int64{216: 1, 217: 1, 220: 0} {
		v, er := e.Value(r, []any{kind, []any{}})
		if er != nil || v != want {
			t.Fatal(kind, v, er)
		}
	}
	if er := tx(a, func(r *storage.Role) error {
		_, er := e.MusterArmy(r, "toggle", map[string]int64{"type": 2}, nil)
		return er
	}); !IsRefusal(er) {
		t.Fatal("early multi-mode")
	}
	st, _ := e.musterState(r, false)
	from, to, _, _ := musterHint(st.Maps[0].Board)
	args := map[string]int64{"fromx": int64(from.X), "fromy": int64(from.Y), "tox": int64(to.X), "toy": int64(to.Y)}
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	run := func(seq int64, op string, args map[string]int64) func(*storage.Role) error {
		return func(r *storage.Role) error {
			_, er := e.LimitedReceipt(r, nonce, seq, "musterArmy."+op, args, func(c *storage.Role) (any, error) { return e.MusterArmy(c, op, args, nil) })
			return er
		}
	}
	kill := run(1, "kill", args)
	abort := errors.New("rollback")
	if er := tx(a, func(r *storage.Role) error {
		if er := kill(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	race(kill)
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, err = e.musterState(r, false)
	if err != nil || st.Morale < 3 || Get(r, Key(13005, 135002)) != 119 {
		t.Fatal("kill replay accounting", st.Morale, err)
	}
	race(run(2, "claim", nil))
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, _ = e.musterState(r, false)
	if int64(len(st.Boxes)) != musterLevel(st.Morale) {
		t.Fatal("level box replay")
	}
	if er := tx(a, func(r *storage.Role) error {
		if _, er := e.MusterArmy(r, "drawoptional", nil, map[int64]int64{1: 1}); er != nil {
			return er
		}
		return e.Grant(r, NewAward(), 135003, 10)
	}); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	before := Get(r, Key(13005, 135003))
	race(run(3, "draw", map[string]int64{"count": 10}))
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(13005, 135003)) != before-10 || Get(r, 3149) != 10 {
		t.Fatal("draw repeated")
	}
	// Make actual legal moves until the original multi-board guide is satisfied.
	if er := tx(a, func(r *storage.Role) error {
		for i := 0; i < 100; i++ {
			st, er := e.musterState(r, false)
			if er != nil {
				return er
			}
			if st.Morale >= 100 {
				return nil
			}
			from, to, _, ok := musterHint(st.Maps[0].Board)
			if !ok {
				return errors.New("no hint")
			}
			if _, er = e.MusterArmy(r, "kill", map[string]int64{"fromx": int64(from.X), "fromy": int64(from.Y), "tox": int64(to.X), "toy": int64(to.Y)}, nil); er != nil {
				return er
			}
		}
		return errors.New("morale not reached")
	}); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	v, err := e.Value(r, []any{int64(220), []any{}})
	if err != nil || v != 1 {
		t.Fatal("guide not backed by actual score", v, err)
	}
	if er := tx(a, func(r *storage.Role) error {
		_, er := e.MusterArmy(r, "toggle", map[string]int64{"type": 2}, nil)
		return er
	}); er != nil {
		t.Fatal(er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := tx(a, func(r *storage.Role) error { _, er := e.MusterArmy(r, "enter", nil, nil); return er }); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	st, _ = e.musterState(r, false)
	if st.Morale != 0 || st.Draws != 0 || len(st.Boxes) != 0 || Get(r, Key(13005, 135002)) != 120 {
		t.Fatal("weekly state or natural recovery")
	}
}
