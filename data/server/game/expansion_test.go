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

// Later-game fixtures intentionally seed prerequisites; they are not a claim that
// the entire campaign was played or that the disabled daily UI is normally open.
func TestExpansionPersistenceAndBoundaries(t *testing.T) {
	c, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		s, e := storage.New(dir)
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, e = storage.OpenConfig(file)
		}
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	account := fmt.Sprintf("expansion-test-%d", time.Now().UnixNano())
	now := time.Date(2026, 10, 21, 15, 59, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: c, Now: func() time.Time { return now }}
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: e}
	registry := game.New(ctx).Registry
	session := &message.Session{Account: account, Authenticated: true}
	initial := func() *storage.Role { return user.Initial(account) }
	seed := func(change func(*storage.Role)) {
		t.Helper()
		_, err := s.Transaction(account, initial, func(r *storage.Role) error { change(r); return e.Sync(r) })
		if err != nil {
			t.Fatal(err)
		}
		role, err := s.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		session.RoleID = role.ID
	}
	load := func() *storage.Role {
		t.Helper()
		r, err := s.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call := func(mod, op string, data any, ok bool) message.Result {
		t.Helper()
		res, err := registry.Dispatch(session, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: data})
		if err != nil {
			t.Fatal(err)
		}
		if (res.Response.Code == nil) != ok {
			t.Fatalf("%s.%s: %v", mod, op, res.Response.Code)
		}
		return res
	}
	seed(func(r *storage.Role) {
		r.Set(5001, 2)
		r.Set(gameplay.Key(13005, 100000), 50)
		r.Set(gameplay.Key(13005, 100021), 200)
	})
	call("leader", "ageUp", nil, false)
	seed(func(r *storage.Role) {
		for _, id := range []int64{101, 102} {
			r.Set(gameplay.Key(1012, id), 1)
		}
	})
	call("leader", "getAgeReward", map[string]any{}, true)
	diamond := gameplay.Get(load(), gameplay.Key(13005, 101000))
	call("leader", "getAgeReward", map[string]any{}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != diamond {
		t.Fatal("age award replay")
	}
	call("leader", "ageUp", nil, true)
	if gameplay.Get(load(), 5001) != 3 {
		t.Fatal("age stage did not advance")
	}
	seed(func(r *storage.Role) {
		r.Set(5001, 4)
		r.Set(gameplay.Key(13005, 100000), 150)
		r.Set(gameplay.Key(13005, 100021), 800)
		for _, id := range []int64{103, 105} {
			r.Set(gameplay.Key(1012, id), 1)
		}
	})
	call("leader", "ageUp", nil, true)
	if gameplay.Get(load(), 1007) != 2 || gameplay.Get(load(), gameplay.Key(13005, 119401)) != 1 {
		t.Fatal("next age or level reward missing")
	}
	// Production fixture: unlock through the actual command and pay its configured costs.
	call("leader", "ageShareAward", map[string]any{"tid": int64(3)}, false)
	call("leader", "ageShareAward", map[string]any{"tid": int64(2)}, true)
	shareDiamond := gameplay.Get(load(), gameplay.Key(13005, 101000))
	call("leader", "ageShareAward", map[string]any{"tid": int64(2)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != shareDiamond || gameplay.Get(load(), gameplay.Key(9007, 2)) != 1 {
		t.Fatal("age share reward replay or missing flag")
	}
	seed(func(r *storage.Role) {
		r.Set(gameplay.Key(1012, 201), 1)
		r.Set(gameplay.Key(13005, 110005), 100000)
		r.Set(gameplay.Key(13005, 100001), 100000)
		r.Set(gameplay.Key(13005, 100000), 1400)
		r.Set(gameplay.Key(3020, 301), 1)
		r.Set(gameplay.Key(2020, 301), 10)
	})
	call("build", "buildUnlock", map[string]any{"buildTid": int64(402)}, true)
	call("build", "addWorker", map[string]any{"buildTid": int64(402), "count": int64(1)}, false)
	call("build", "childLvUp", map[string]any{"childTid": int64(102), "addLv": int64(1)}, true)
	call("build", "addWorker", map[string]any{"buildTid": int64(402), "count": int64(1)}, true)
	before := gameplay.Get(load(), gameplay.Key(13005, 100001))
	now = now.Add(10 * time.Second)
	call("build", "settleResInc", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != before+10 {
		t.Fatal("worker production mismatch")
	}
	call("peopleChart", "unlock", map[string]any{"tid": int64(1)}, true)
	now = now.Add(time.Second)
	call("build", "settleResInc", nil, true)
	r := load()
	if r.State["production:remainder:402"] != 50 {
		t.Fatalf("fraction lost: %v", r.State)
	}
	s.Close()
	s = open()
	ctx.Store = s
	now = now.Add(19 * time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := registry.Dispatch(&message.Session{Account: account, Authenticated: true}, proto.Request{Sequence: 2, Module: "build", Operation: "settleResInc"})
			if err != nil || res.Response.Code != nil {
				t.Errorf("concurrent settle: %v %v", err, res.Response.Code)
			}
		}()
	}
	wg.Wait()
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != before+31 {
		t.Fatal("fraction/restart/concurrent settlement mismatch")
	}
	// Normal config keeps this feature locked; only this isolated test enables it.
	call("task", "getDailyTaskBoxAward", nil, false)
	seed(func(r *storage.Role) { r.Set(gameplay.Key(2004, 406), 1) })
	call("task", "comFinish", []any{int64(1)}, true)
	seed(func(r *storage.Role) { r.Set(1092, 2) })
	call("task", "comFinish", []any{int64(2)}, true)
	call("build", "collect", map[string]any{"buildTidL": []any{int64(102)}, "clickCountL": []any{int64(1)}}, true)
	call("task", "comFinish", []any{int64(3)}, true)
	a := call("task", "getDailyTaskBoxAward", nil, true).Response.Data.(*gameplay.Award)
	if len(a.IDs) != 9 {
		t.Fatalf("three eligible boxes: %+v", a)
	}
	if len(call("task", "getDailyTaskBoxAward", nil, true).Response.Data.(*gameplay.Award).IDs) != 0 {
		t.Fatal("box replay")
	}
	call("leader", "getDayReward", nil, true)
	dayDiamond := gameplay.Get(load(), gameplay.Key(13005, 101000))
	call("leader", "getDayReward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != dayDiamond {
		t.Fatal("daily reward replay")
	}
	now = now.Add(2 * time.Minute)
	call("task", "comFinish", []any{int64(3)}, false)
	call("task", "comFinish", []any{int64(1)}, true)
	call("task", "getDailyTaskBoxAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 101055)) != 10 {
		t.Fatal("daily score reset failed")
	}
	call("leader", "getDayReward", nil, true)
	s.Close()
	s = open()
	ctx.Store = s
	if gameplay.Get(load(), gameplay.Key(32010, 1)) != 1 || gameplay.Get(load(), gameplay.Key(27010, 1)) != 3 {
		t.Fatal("daily claim persistence failed")
	}
}
