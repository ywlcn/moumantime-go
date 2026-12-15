package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestDecorationUnlockConcurrentAndReopen(t *testing.T) {
	dir, file := t.TempDir(), os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if file != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(2000000000, 0) }}
	for _, tc := range []struct {
		op                         string
		id, token, field, duration int64
	}{
		{"unlockBorder", 101, 119101, 22003, 0},
		{"unlockBorder", 255, 119251, 22003, 0},
		{"unlockBubble", 2, 119801, 23003, 1296000},
		{"unlockBadge", 1, 124001, 29003, 604800},
	} {
		account := fmt.Sprintf("decorate-unlock-%d-%s", time.Now().UnixNano(), tc.op)
		initial := func() *storage.Role { return user.Initial(account) }
		r, err := a.Transaction(account, initial, func(r *storage.Role) error {
			r.Set(gameplay.Key(13005, tc.token), 2)
			r.Set(gameplay.Key(2004, 970), 1)
			r.Set(6071, 7)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		call := func(s *storage.Store, module, op string, data any) (message.Result, error) {
			reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
			return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
		}
		out, err := call(a, "decorate", tc.op, map[string]any{"tid": tc.id, "extra": 1})
		if err != nil || out.Response.Code == nil {
			t.Fatal("invalid request", err)
		}
		var wg sync.WaitGroup
		for _, s := range []*storage.Store{a, b} {
			wg.Add(1)
			go func(s *storage.Store) {
				defer wg.Done()
				out, err := call(s, "decorate", tc.op, map[string]any{"tid": tc.id})
				if err != nil || out.Response.Code != nil {
					t.Errorf("unlock: %v %v", err, out.Response.Code)
				}
			}(s)
		}
		wg.Wait()
		wish := int64(0)
		for _, pet := range cfg.Tables["Pet"] {
			if !pet.B("pool_ban") && pet.N("quality") == cfg.Constants.N("PET_WISH_QUALITY") {
				wish = pet.N("tid")
				break
			}
		}
		out, err = call(a, "pet", "setWish", map[string]any{"tid": wish})
		if err != nil || out.Response.Code != nil {
			t.Fatal("wish", err, out.Response.Code)
		}
		c := open()
		_, err = a.Transaction(account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 117001), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		figureWins := make(chan bool, 2)
		for _, store := range []*storage.Store{a, b} {
			wg.Add(1)
			go func(store *storage.Store) {
				defer wg.Done()
				out, err := call(store, "decorate", "figureLevelUp", map[string]any{"tid": int64(117001)})
				if err != nil {
					t.Errorf("figure: %v", err)
				}
				figureWins <- err == nil && out.Response.Code == nil
			}(store)
		}
		wg.Wait()
		close(figureWins)
		figureCount := 0
		for win := range figureWins {
			if win {
				figureCount++
			}
		}
		if figureCount != 1 {
			t.Fatal("one figure token upgraded twice")
		}
		suit := cfg.Tables["PetSuit"][0]
		_, err = a.Transaction(account, initial, func(r *storage.Role) error {
			for _, raw := range suit.A("pets") {
				id := gameconfig.Number(raw)
				r.Set(gameplay.Key(1071, id), 1)
				r.Set(gameplay.Key(2071, id), 1)
				r.Set(gameplay.Key(3071, id), 0)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		wins := make(chan bool, 2)
		for _, store := range []*storage.Store{a, b} {
			wg.Add(1)
			go func(store *storage.Store) {
				defer wg.Done()
				out, err := call(store, "pet", "activeSuit", map[string]any{"tid": suit.N("tid")})
				if err != nil {
					t.Errorf("pet suit: %v", err)
				}
				wins <- err == nil && out.Response.Code == nil
			}(store)
		}
		wg.Wait()
		close(wins)
		count := 0
		for win := range wins {
			if win {
				count++
			}
		}
		if count != 1 {
			t.Fatal("suit activation crossed unmet star gate", count)
		}
		x, err := c.LoadOrCreate(account, initial)
		c.Close()
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(x, gameplay.Key(4071, suit.N("tid"))) != 1 {
			t.Fatal("suit activation not durable")
		}
		if gameplay.Get(x, gameplay.Key(34003, 117001)) != 1 || gameplay.Get(x, gameplay.Key(13005, 117001)) != 0 {
			t.Fatal("figure state not durable")
		}
		want, stock := int64(-1), int64(1)
		if tc.id == 255 {
			stock = 0
			if gameplay.Get(x, gameplay.Key(30003, 255)) != 2 {
				t.Fatal("border skill levels not durable")
			}
		}
		if tc.duration > 0 {
			want = e.Sec() + 2*tc.duration
			stock = 0
		}
		if gameplay.Get(x, gameplay.Key(tc.field, tc.id)) != want || gameplay.Get(x, gameplay.Key(13005, tc.token)) != stock || gameplay.Get(x, 5071) != wish || gameplay.Get(x, 6071) != 7 {
			t.Fatal("reopened unlock/wish mismatch", tc.op)
		}
		if tc.duration > 0 {
			out, err = call(a, "decorate", tc.op, map[string]any{"tid": tc.id})
			if err != nil || out.Response.Code == nil {
				t.Fatal("empty token accepted", err)
			}
		}
	}
}
