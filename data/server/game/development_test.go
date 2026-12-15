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
	"testing"
	"time"
)

func TestHouseGiantAndOfflineTransactions(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		s, e := storage.New(dir)
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, e = storage.OpenConfig(p)
		}
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	store := open()
	defer func() { store.Close() }()
	now := time.Unix(1792580000, 0)
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("development-test-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	ctx := &message.Context{Engine: engine, Store: store, Initialize: user.Initial}
	reg := game.New(ctx).Registry
	sess := &message.Session{Account: account, Authenticated: true}
	change := func(f func(*storage.Role) error) {
		t.Helper()
		if _, e := store.Transaction(account, init, f); e != nil {
			t.Fatal(e)
		}
	}
	load := func() *storage.Role {
		t.Helper()
		r, e := store.LoadOrCreate(account, init)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	call := func(module, op string, data any, success bool) message.Result {
		t.Helper()
		r, e := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
		if e != nil {
			t.Fatal(e)
		}
		if (r.Response.Code == nil) != success {
			t.Fatalf("%s.%s: %v", module, op, r.Response.Code)
		}
		return r
	}
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 164000), 1000)
		r.Set(gameplay.Key(13005, 112001), 50)
		r.Set(gameplay.Key(13005, 100011), 10000)
		return engine.Sync(r)
	})
	call("house", "itemActive", map[string]any{"tid": int64(163100)}, true)
	pieces := gameplay.Get(load(), gameplay.Key(13005, 164000))
	call("house", "itemActive", map[string]any{"tid": int64(163100)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 164000)) != pieces {
		t.Fatal("activation replay consumed pieces")
	}
	call("house", "itemLvUp", map[string]any{"tid": int64(163100)}, true)
	call("house", "sceneUnlock", map[string]any{"tid": int64(1)}, true)
	valid := map[string]any{"scene": int64(1), "slot": int64(1), "item": int64(163100)}
	invalid := map[string]any{"scene": int64(1), "slot": int64(2), "item": int64(163100)}
	call("house", "houseItemShow", []any{valid, invalid}, false)
	if gameplay.Get(load(), gameplay.Key(2300, 1001)) != 0 {
		t.Fatal("partial batch placement committed")
	}
	call("house", "houseItemShow", []any{valid}, true)
	call("giant", "unlock", map[string]any{"tid": int64(102001)}, true)
	call("giant", "unlock", map[string]any{"tid": int64(102001)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 112001)) != 0 {
		t.Fatal("wrong summon cost")
	}
	call("giant", "levelUp", map[string]any{"tid": int64(102001), "addLv": int64(2)}, true)
	if gameplay.Get(load(), gameplay.Key(2022, 102001)) != 3 || gameplay.Get(load(), gameplay.Key(13005, 100011)) != 9978 {
		t.Fatal("giant level curve mismatch")
	}
	call("giant", "levelUp", map[string]any{"tid": int64(102001), "addLv": int64(100)}, false)
	call("giant", "breakThrough", map[string]any{"tid": int64(102001)}, false)
	visit := func(count int64, free bool, ok bool) message.Result {
		return call("giant", "visit", map[string]any{"chapter": int64(1), "count": count, "isFree": free}, ok)
	}
	visit(1, false, false)
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 139), 1)
		r.Set(gameplay.Key(13005, 110130), 20)
		return nil
	})
	visit(1, false, true)
	if gameplay.Get(load(), 1092) != 1 || gameplay.Get(load(), gameplay.Key(13005, 110130)) != 19 {
		t.Fatal("visit count or cost mismatch")
	}
	visit(1, true, true)
	visit(1, true, true)
	visit(1, true, false)
	if gameplay.Get(load(), 1092) != 3 {
		t.Fatal("free visit refusal changed state")
	}
	visit(5, false, true)
	if gameplay.Get(load(), 1092) != 8 {
		t.Fatal("batch visit count mismatch")
	}
	now = now.Add(24 * time.Hour)
	visit(1, true, true)
	if gameplay.Get(load(), gameplay.Key(4092, 1)) != 1 {
		t.Fatal("free visits failed to reset")
	}
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(1012, 212), 1)
		r.Set(gameplay.Key(3020, 402), 1)
		r.Set(gameplay.Key(2020, 402), 1)
		r.Set(gameplay.Key(4020, 402), 1)
		r.Set(5020, now.Unix()-10000)
		return engine.PrepareOffline(r)
	})
	before := gameplay.Get(load(), gameplay.Key(13005, 100001))
	// A repeated login must preserve pending credit without counting the same interval twice.
	change(engine.PrepareOffline)
	call("build", "settleOfflineAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != before+7200 {
		t.Fatal("offline cap or duplicate preparation mismatch")
	}
	call("build", "settleOfflineAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != before+7200 {
		t.Fatal("offline replay")
	}
	store.Close()
	store = open()
	ctx.Store = store
	if gameplay.Get(load(), gameplay.Key(2300, 1001)) != 163100 || gameplay.Get(load(), gameplay.Key(2022, 102001)) != 3 {
		t.Fatal("development state lost after reopen")
	}
	call("build", "settleOfflineAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != before+7200 {
		t.Fatal("offline claim lost after reopen")
	}
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 6163), 1)
		r.Set(gameplay.Key(2004, 6124), 1)
		r.Set(gameplay.Key(13005, 163001), 2)
		r.Set(gameplay.Key(13005, 112001), 100)
		return nil
	})
	call("giant", "starUp", map[string]any{"tid": int64(102001), "useAnyGiantPiece": false}, true)
	if gameplay.Get(load(), gameplay.Key(8022, 102001)) != 1 {
		t.Fatal("star upgrade not saved")
	}
	call("house", "draw", map[string]any{"tid": int64(1), "count": int64(1), "useItem": int64(163001)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 163001)) != 1 || gameplay.Get(load(), 11300) != 1 {
		t.Fatal("house draw cost or count mismatch")
	}
	call("house", "draw", map[string]any{"tid": int64(1), "count": int64(10), "useItem": int64(163001)}, false)
	call("house", "activeAndLvUpAll", nil, true)
	if gameplay.Get(load(), gameplay.Key(1300, 163100)) <= 2 {
		t.Fatal("batch furniture upgrade did not advance")
	}
	bonusBefore := gameplay.Get(load(), gameplay.Key(13005, 100001))
	call("build", "gainOfflineAdAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != bonusBefore+1800 {
		t.Fatal("ad bonus did not use captured production")
	}
	call("build", "gainOfflineAdAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != bonusBefore+1800 {
		t.Fatal("ad bonus replay")
	}
	call("build", "gainOfflineCardAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != bonusBefore+1800 {
		t.Fatal("inactive card granted a bonus")
	}
	change(func(r *storage.Role) error { r.Set(28063, 1); return nil })
	call("build", "gainOfflineCardAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != bonusBefore+2800 {
		t.Fatal("card bonus exceeded remaining offline duration")
	}
	store.Close()
	store = open()
	ctx.Store = store
	call("build", "gainOfflineCardAward", nil, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != bonusBefore+2800 {
		t.Fatal("offline bonus duplicated after reopening store")
	}
	call("house", "releaseRecord", nil, true)
	tickets := gameplay.Get(load(), gameplay.Key(13005, 163001))
	call("house", "adDraw", map[string]any{"tid": 1}, true)
	call("house", "adDraw", map[string]any{"tid": 1}, true)
	call("house", "adDraw", map[string]any{"tid": 1}, false)
	if gameplay.Get(load(), gameplay.Key(9300, 1)) != 2 || gameplay.Get(load(), gameplay.Key(13005, 163001)) != tickets {
		t.Fatal("house ad quota or currency wrong")
	}
	store.Close()
	store = open()
	ctx.Store = store
	call("house", "adDraw", map[string]any{"tid": 1}, false)
	now = now.Add(24 * time.Hour)
	call("house", "adDraw", map[string]any{"tid": 1}, true)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 101000), 2000000); return nil })
	call("house", "shopRefresh", nil, true)
	call("house", "shopBuy", map[string]any{"idx": 1}, true)
	paid := gameplay.Get(load(), gameplay.Key(13005, 101000))
	call("house", "shopBuy", map[string]any{"idx": 1}, false)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != paid {
		t.Fatal("duplicate shop debit")
	}
	tickets = gameplay.Get(load(), gameplay.Key(13005, 163001))
	call("house", "gainNpcAward", map[string]any{"tid": 1}, true)
	call("house", "gainNpcAward", map[string]any{"tid": 1}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 163001)) != tickets+1 {
		t.Fatal("NPC replay")
	}
	call("house", "gainNpcAward", map[string]any{"tid": 999}, false)
}
