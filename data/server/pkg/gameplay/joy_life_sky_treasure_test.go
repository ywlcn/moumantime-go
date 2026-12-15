package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJoyLifeSkyTreasureDurable(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("sky-treasure-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 20121, Account: account, Attributes: map[string]any{}}
		r.Set(1061, time.Now().UnixNano()%100000000+1)
		r.Set(Key(2004, 5150), true)
		r.Set(Key(13005, 101000), 10)
		r.Set(Key(2005, 101000), 10)
		return r
	}
	initial := maker()
	if _, err = e.JoyLifeSkyTreasureScope(initial); !IsRefusal(err) {
		t.Fatal("unentered")
	}
	r, err := a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := e.JoyLifeSkyTreasureScope(r)
	if err != nil {
		t.Fatal(err)
	}
	draw := func(s *storage.Store, abort bool) (any, error) {
		var out any
		_, er := s.TransactionMany(map[string]func() *storage.Role{account: maker, scope: func() *storage.Role { return ChatInitial(scope) }}, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.JoyLifeSkyTreasureDraw(rs[scope], rs[account])
			if x == nil && abort {
				return errors.New("forced rollback")
			}
			return x
		})
		return out, er
	}
	for i := 0; i < 9; i++ {
		out, er := draw(a, false)
		if er != nil || out.(map[string]any)["bigReward"] != false {
			t.Fatal("ordinary", out, er)
		}
	}
	if _, er := draw(a, true); er == nil {
		t.Fatal("abort")
	}
	r, err = b.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := readPrivate[*joySkyTreasure](r, "joy-sky:treasure")
	room, _ := b.LoadOrCreate(scope, func() *storage.Role { return ChatInitial(scope) })
	msgs, _, _ := ChatRead(room, 0)
	if st.Draws != 9 || Get(r, Key(13005, 101000)) != 1 || Get(r, Key(13005, 177106)) != 9 || len(msgs) != 0 {
		t.Fatal("rollback leaked")
	}
	var wg sync.WaitGroup
	var wins atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			out, er := draw(s, false)
			if er == nil {
				wins.Add(1)
				if out.(map[string]any)["bigReward"] != true {
					t.Error("lost pity")
				}
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("overdraw", wins.Load())
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, _ = readPrivate[*joySkyTreasure](r, "joy-sky:treasure")
	room, _ = c.LoadOrCreate(scope, func() *storage.Role { return ChatInitial(scope) })
	msgs, _, _ = ChatRead(room, 0)
	if st.Draws != 10 || Get(r, Key(13005, 101000)) != 0 || Get(r, Key(2005, 101000)) != 10 || Get(r, Key(13005, 177106)) != 12 || len(msgs) != 1 || msgs[0].Content != "20121|177106=3" {
		t.Fatal("durable pity/assets/broadcast", st, len(msgs))
	}
	if _, er := draw(c, false); !IsRefusal(er) {
		t.Fatal("empty funds")
	}
	if _, er := e.ChatSend(room, r, "1005-817", "20121|177106=999", 1); !IsRefusal(er) {
		t.Fatal("forged broadcast")
	}
	r.Set(1061, Get(r, 1061)+1)
	if _, er := e.JoyLifeSkyTreasureDraw(room, r); !IsRefusal(er) {
		t.Fatal("server mismatch")
	}
	r.Set(1061, Get(r, 1061)-1)
	start, end, _ := e.activityPeriod()
	now = time.Unix(end, 0)
	r.Set(Key(13005, 101000), 1)
	if _, er := e.JoyLifeSkyTreasureDraw(room, r); !IsRefusal(er) {
		t.Fatal("closed")
	}
	now = time.Unix(start+7*86400+1, 0)
	if _, er := e.JoyLifeSkyTreasureScope(r); !IsRefusal(er) {
		t.Fatal("old participation")
	}
	_, err = e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
	if err != nil {
		t.Fatal(err)
	}
	scope2, err := e.JoyLifeSkyTreasureScope(r)
	if err != nil || scope2 == scope {
		t.Fatal("weekly scope", err)
	}
	out, err := e.JoyLifeSkyTreasureDraw(ChatInitial(scope2), r)
	if err != nil || out.(map[string]any)["bigReward"] != false {
		t.Fatal("new week", err)
	}
}
