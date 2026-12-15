package game_test

import (
	"fmt"
	"os"
	"reflect"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestMainlineTransactions(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		s, err := storage.New(dir)
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("mainline-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	ctx := &message.Context{Engine: e, Store: s, Initialize: user.Initial}
	reg := game.New(ctx).Registry
	sess := &message.Session{Account: account, Authenticated: true}
	change := func(f func(*storage.Role) error) {
		t.Helper()
		if _, err := s.Transaction(account, init, f); err != nil {
			t.Fatal(err)
		}
	}
	load := func() *storage.Role {
		t.Helper()
		r, err := s.LoadOrCreate(account, init)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call := func(mod, op string, data any, ok bool) message.Result {
		t.Helper()
		before := load()
		res, err := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: data})
		if err != nil || (res.Response.Code == nil) != ok {
			t.Fatalf("%s.%s: %v %v", mod, op, res.Response.Code, err)
		}
		if !ok && !reflect.DeepEqual(before, load()) {
			t.Fatalf("%s.%s refused but changed durable state", mod, op)
		}
		return res
	}
	change(func(r *storage.Role) error { return e.Sync(r) })
	call("hunt", "refresh", nil, false)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(1012, 101), 1); return nil })
	call("hunt", "refresh", nil, true)
	call("hunt", "fightFail", nil, true)
	call("hunt", "reset", nil, false)
	now = now.Add(11 * time.Second)
	call("hunt", "reset", nil, true)
	call("hunt", "fightWin", nil, true)
	call("hunt", "fightWin", nil, false)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(1012, 103), 1); r.Set(31010, 1); return e.Sync(r) })
	now = now.Add(2 * time.Second)
	call("hunt", "refresh", nil, true)
	call("hunt", "fightWin", nil, true)
	if gameplay.Get(load(), gameplay.Key(1031, 2)) != 1 || gameplay.Get(load(), gameplay.Key(27010, 10205)) != 2 {
		t.Fatal("deer hunt did not produce mainline condition")
	}
	call("task", "comFinish", []any{int64(10205)}, true)
	food := gameplay.Get(load(), gameplay.Key(13005, 100002))
	call("task", "comFinish", []any{int64(10205)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100002)) != food {
		t.Fatal("duplicate mainline reward")
	}
	change(func(r *storage.Role) error {
		for _, id := range []int64{951, 990, 164, 114} {
			r.Set(gameplay.Key(2004, id), 1)
		}
		for _, id := range []int64{301, 402} {
			r.Set(gameplay.Key(3020, id), 1)
			r.Set(gameplay.Key(2020, id), 20)
		}
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 20)
		r.Set(gameplay.Key(8022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		for _, id := range []int64{100001, 100002, 101000, 116001, 116002} {
			r.Set(gameplay.Key(13005, id), 100000000)
		}
		r.Set(gameplay.Key(13005, 110114), 10)
		r.Set(gameplay.Key(13005, 100000), 1000)
		r.Set(gameplay.Key(27020, e.Factory(402).N("tid")), 10)
		for _, seat := range cfg.Tables["BuildSeat"] {
			if seat.N("build") == 402 {
				r.Set(gameplay.Key(11020, seat.N("tid")), 1)
				break
			}
		}
		return e.Sync(r)
	})
	prod := gameplay.Get(load(), gameplay.Key(7020, 402))
	call("build", "appoint", map[string]any{"giantTid": 102001, "buildTid": 402}, true)
	if gameplay.Get(load(), gameplay.Key(7020, 402)) <= prod {
		t.Fatal("appointment did not increase production")
	}
	call("build", "appoint", map[string]any{"giantTid": 999, "buildTid": 402}, false)
	res := call("build", "appoint", map[string]any{"giantTid": 102001}, true)
	found := false
	for i := 0; i < len(res.Response.Changed); i += 2 {
		if res.Response.Changed[i] == gameplay.Key(14022, 102001) {
			found = true
		}
	}
	if !found {
		t.Fatal("unappointment not sent to client")
	}
	call("build", "addWorker", map[string]any{"buildTid": 402, "count": 50}, true)
	if v, err := e.Value(load(), []any{int64(41), []any{int64(50), int64(402)}}); err != nil || v != 50 {
		t.Fatal("worker condition", v, err)
	}
	call("box", "openBox", map[string]any{"boxId": 110114, "count": 11}, false)
	call("box", "openBox", map[string]any{"boxId": 110114, "count": 10}, true)
	call("box", "gainBoxAward", map[string]any{"isBatch": false}, true)
	boxes := gameplay.Get(load(), gameplay.Key(13005, 110115))
	call("box", "gainBoxAward", map[string]any{"isBatch": false}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 110115)) != boxes {
		t.Fatal("score award duplicated")
	}
	call("tour", "tour", map[string]any{"mapType": 1, "isBatch": true}, true)
	if gameplay.Get(load(), 4066) != 10 {
		t.Fatal("tour count")
	}
	call("tour", "tour", map[string]any{"mapType": 1, "isBatch": false}, false)
	now = now.Add(2520 * time.Second)
	call("tour", "tour", map[string]any{"mapType": 1, "isBatch": false}, true)
	call("car", "unlockCar", map[string]any{"tid": 1}, true)
	for i := 0; i < 14; i++ {
		call("car", "carStarLevelUp", nil, true)
	}
	if v, err := e.Value(load(), []any{int64(57), []any{int64(2), int64(5)}}); err != nil || v != 1 {
		t.Fatal("car mainline condition")
	}
	call("market", "build", map[string]any{"tid": 100001}, true)
	call("market", "addGoods", map[string]any{"tid": 100001, "slots": []any{int64(1), int64(1)}, "counts": []any{int64(1), int64(1)}}, false)
	stocked := call("market", "addGoods", map[string]any{"tid": 100001, "slots": []any{int64(1)}, "counts": []any{int64(1)}}, true)
	stockSent := false
	for i := 0; i < len(stocked.Response.Changed); i += 2 {
		if stocked.Response.Changed[i] == int64(15074) {
			stockSent = true
		}
	}
	if !stockSent || gameplay.Get(load(), 15074) != 1 {
		t.Fatal("listing count missing from native response")
	}
	call("market", "settleAward", nil, true)
	if gameplay.Get(load(), 31074) != 0 {
		t.Fatal("sale completed before elapsed")
	}
	now = now.Add(61 * time.Second)
	call("market", "settleAward", nil, true)
	coins := gameplay.Get(load(), gameplay.Key(13005, 100011))
	call("market", "settleAward", nil, true)
	if gameplay.Get(load(), 15074) != 1 || gameplay.Get(load(), gameplay.Key(13005, 100011)) != coins {
		t.Fatal("market sale replay")
	}
	call("climb", "fight", map[string]any{"rank": 1, "count": 1, "targetId": 0}, false)
	call("climb", "fight", map[string]any{"rank": 1000, "count": 5, "targetId": 0}, true)
	if gameplay.Get(load(), 10036) != 5 {
		t.Fatal("climb fight count")
	}
	change(func(r *storage.Role) error {
		r.Set(3012, 103)
		r.Set(4012, now.Unix())
		r.Set(5012, now.Unix()+3600)
		return nil
	})
	call("tech", "speedUpAd", map[string]any{"useDiamond": false}, true)
	call("tech", "speedUpAd", map[string]any{"useDiamond": false}, false)
	change(func(r *storage.Role) error { r.Set(31010, 4); return e.Sync(r) })
	for _, trigger := range []int64{11, 12, 13} {
		call("mapEvent", "triggerNode", map[string]any{"tid": trigger}, true)
		ev := cfg.Get("EventTriggerNode", trigger).N("event")
		call("mapEvent", "gainAward", map[string]any{"tid": ev}, true)
		call("mapEvent", "gainAward", map[string]any{"tid": ev}, true)
	}
	for _, task := range []int64{10601, 10602, 10603} {
		if gameplay.Get(load(), gameplay.Key(27010, task)) != 2 {
			t.Fatalf("map reward did not fulfill %d", task)
		}
	}
	call("tower", "fight", map[string]any{"crush": false}, false)
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 980), 1)
		r.Set(gameplay.Key(2022, 102001), 1000)
		return e.Sync(r)
	})
	call("tower", "selectPack", map[string]any{"tid": 1}, false)
	for i := int64(1); i <= 20; i++ {
		call("tower", "fight", map[string]any{"crush": true}, true)
		if gameplay.Get(load(), 1073) != i {
			t.Fatalf("tower fight did not win floor %d", i)
		}
	}
	if v, err := e.Value(load(), []any{int64(25), []any{int64(20)}}); err != nil || v != 20 {
		t.Fatal("tower condition not produced")
	}
	choice := gameplay.Get(load(), gameplay.Key(5073, 0))
	call("tower", "selectPack", map[string]any{"tid": choice}, true)
	choice = gameplay.Get(load(), gameplay.Key(5073, 0))
	call("tower", "selectPack", map[string]any{"tid": choice}, true)
	call("tower", "selectPack", map[string]any{"tid": choice}, false)
	call("tower", "setAutoPreference", map[string]any{"tidList": []any{1, 1}}, false)
	call("tower", "setAutoPreference", map[string]any{"tidList": []any{1, 2, 3}}, true)
	now = now.Add(24 * time.Hour)
	change(func(r *storage.Role) error { return e.Sync(r) })
	if gameplay.Get(load(), 1073) != 0 || gameplay.Get(load(), 2073) != 20 || gameplay.Get(load(), gameplay.Key(6073, choice)) != 0 {
		t.Fatal("tower daily reset damaged history or preserved daily progress")
	}
	call("tower", "scan", nil, true)
	call("tower", "scan", nil, false)
	if gameplay.Get(load(), 1073) != 15 {
		t.Fatal("tower scan target")
	}
	firstBoxes := gameplay.Get(load(), gameplay.Key(13005, 110114))
	call("tower", "fight", map[string]any{"crush": false}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 110114)) != firstBoxes {
		t.Fatal("tower first-clear reward repeated after daily reset")
	}
	call("rift", "startBattle", map[string]any{"levelId": 100001, "crush": false}, false)
	now = time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5030), 1)
		for _, g := range cfg.Tables["Giant"] {
			if g.N("soldier_type") == 1 {
				r.Set(gameplay.Key(1022, g.N("tid")), 1)
				r.Set(gameplay.Key(2022, g.N("tid")), 1000)
			}
		}
		return e.Sync(r)
	})
	call("rift", "startBattle", map[string]any{"levelId": 100020, "crush": true}, false)
	for id := int64(100001); id <= 100020; id++ {
		call("rift", "startBattle", map[string]any{"levelId": id, "crush": true}, true)
		if gameplay.Get(load(), gameplay.Key(17073, 1)) != id {
			t.Fatalf("rift stage %d did not win", id)
		}
	}
	call("rift", "startBattle", map[string]any{"levelId": 100020, "crush": false}, false)
	if gameplay.Get(load(), gameplay.Key(27010, 1001)) != 2 {
		t.Fatal("rift chapter did not complete its task")
	}
	call("task", "comFinish", []any{int64(1001)}, true)
	riftReward := gameplay.Get(load(), gameplay.Key(13005, 116001))
	call("task", "comFinish", []any{int64(1001)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 116001)) != riftReward {
		t.Fatal("rift task reward replay")
	}
	now = now.Add(3 * 24 * time.Hour)
	call("rift", "startBattle", map[string]any{"levelId": 100021, "crush": false}, false)
	before := load()
	s.Close()
	s = open()
	ctx.Store = s
	if !reflect.DeepEqual(before, load()) {
		t.Fatal("mainline state changed after storage reopen")
	}
}
