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

func TestRocketFlightDurableTimer(t *testing.T) {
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
	prefix := fmt.Sprintf("rocket-flight-%d", time.Now().UnixNano())
	owner, world := prefix+"o", prefix+"w"
	server := time.Now().UnixMicro()
	initOwner := func() *storage.Role {
		r := &storage.Role{Account: owner, ID: 918411, Attributes: map[string]any{}}
		r.Set(1061, server)
		r.Set(3001, 31)
		r.Set(Key(2004, 8034), true)
		r.Set(Key(13005, 181003), 1)
		return r
	}
	scope, err := e.RocketNoticeScope(initOwner())
	if err != nil {
		t.Fatal(err)
	}
	inits := map[string]func() *storage.Role{
		owner: initOwner, world: func() *storage.Role { return &storage.Role{Account: world, ID: 918412, Attributes: map[string]any{}} },
		scope: func() *storage.Role { return ChatInitial(scope) },
	}
	load := func(st *storage.Store, key string) *storage.Role {
		r, er := st.LoadOrCreate(key, inits[key])
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	_, err = a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		_, er := e.RocketMakeWithNotice(rs[world], rs[owner], rs[scope], "launch", RocketMakeInput{ItemID: 181003})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	advance := func(st *storage.Store, fail bool) error {
		_, er := st.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			_, er := e.AdvanceRocketFlight(rs[world], rs[owner], rs[scope], 1)
			if er != nil {
				return er
			}
			if fail {
				return errors.New("injected flight rollback")
			}
			return nil
		})
		return er
	}
	check := func(st *storage.Store, count int, material int64) {
		rows, _, er := ChatRead(load(st, scope), 0)
		if er != nil || len(rows) != count {
			t.Fatalf("notices %v %v", rows, er)
		}
		if got := Get(load(st, owner), Key(13005, 181002)); got != material {
			t.Fatalf("material %d want %d", got, material)
		}
		for _, m := range rows {
			if m.RoomID != "1005-841" || m.ContentType != 28 {
				t.Fatal(m)
			}
		}
	}
	now = now.Add(3599 * time.Second)
	if err = advance(a, false); err != nil {
		t.Fatal(err)
	}
	check(a, 1, 0)
	now = now.Add(time.Second)
	if err = advance(a, true); err == nil {
		t.Fatal("expected failure")
	}
	check(a, 1, 0)
	if err = advance(a, false); err != nil {
		t.Fatal(err)
	}
	check(a, 2, 0)
	rows, _, _ := ChatRead(load(a, scope), 0)
	if rows[1].SendTime != now.UnixMilli() || rows[1].Content != "2|918411|1" {
		t.Fatal(rows)
	}
	// No settle or login request: completion alone must credit recovery once.
	now = now.Add(60 * time.Second)
	if err = advance(a, true); err == nil {
		t.Fatal("expected failure")
	}
	check(a, 2, 0)
	c := open()
	defer c.Close()
	check(c, 2, 0)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			errs <- advance(st, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	check(c, 3, 1)
	jobs, err := e.RocketFlightJobs(load(c, world))
	if err != nil || len(jobs) != 0 {
		t.Fatal(jobs, err)
	}
	_, err = c.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		out, er := e.RocketMakeWithNotice(rs[world], rs[owner], rs[scope], "settle", RocketMakeInput{})
		if er != nil {
			return er
		}
		v := out.(map[string]any)["list"].([]any)[0].(map[string]any)
		if v["recovered"] != true {
			t.Fatal("missing recovery result", v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	check(c, 3, 1)
	if Get(load(c, owner), Key(13005, 182001)) != 1 {
		t.Fatal("ship not granted")
	}
	// Changing current period/server cannot reroute an already launched event.
	now = now.Add(7 * 24 * time.Hour)
	if err = advance(c, false); err != nil {
		t.Fatal(err)
	}
	check(c, 3, 1)
	w, _ := rocketWorld(load(c, world))
	x := w.Launches[1]
	if !x.Completed || !x.Recovered || x.NoticeScope != scope {
		t.Fatal(x)
	}
}
