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

func TestCompletionTransactions(t *testing.T) {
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
	store := open()
	defer func() { store.Close() }()
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("completion-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	ctx := &message.Context{Engine: e, Store: store, Initialize: user.Initial}
	reg := game.New(ctx).Registry
	sess := &message.Session{Account: account, Authenticated: true}
	change := func(fn func(*storage.Role) error) {
		if _, err := store.Transaction(account, init, fn); err != nil {
			t.Fatal(err)
		}
	}
	load := func() *storage.Role {
		r, err := store.LoadOrCreate(account, init)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call := func(mod, op string, data any, ok bool) message.Result {
		r, err := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: data})
		if err != nil || (r.Response.Code == nil) != ok {
			t.Fatalf("%s.%s: %v %v", mod, op, r.Response.Code, err)
		}
		return r
	}
	call("role", "updateDt", []any{int64(2014), true}, false)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(6010, 100), 2); return nil })
	call("role", "updateDt", []any{gameplay.Key(2014, 1), true}, false)
	call("role", "updateDt", []any{int64(2014), int64(2)}, false)
	call("role", "updateDt", []any{int64(2014), true, int64(5001), int64(999)}, false)
	if gameplay.Get(load(), 2014) != 0 {
		t.Fatal("refused batch saved river completion")
	}
	call("role", "updateDt", []any{int64(2014), true}, true)
	call("role", "updateDt", []any{int64(2014), false}, false)
	call("mapEvent", "commit", map[string]any{"tid": int64(30), "arg": int64(0)}, false)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(11010, 2004), 1); return nil })
	call("mapEvent", "commit", map[string]any{"tid": int64(30), "arg": int64(2)}, false)
	choiceResult := call("mapEvent", "commit", map[string]any{"tid": int64(30), "arg": int64(0)}, true)
	if choiceResult.Response.Data.(map[string]any)["award"] == nil {
		t.Fatal("missing choice award wire field")
	}
	call("mapEvent", "commit", map[string]any{"tid": int64(30), "arg": int64(1)}, false)
	if value, err := e.Value(load(), []any{int64(144), []any{}}); err != nil || value != 1 {
		t.Fatalf("river finish condition: %d %v", value, err)
	}
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 6120), 1)
		r.Set(gameplay.Key(2004, 6124), 1)
		r.Set(gameplay.Key(2004, 10), 1)
		r.Set(gameplay.Key(8300, 1), 199)
		r.Set(gameplay.Key(13005, 163001), 20)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		r.Set(gameplay.Key(13005, 112001), 53)
		r.Set(6030, 100)
		r.Set(7030, 100)
		r.Set(8030, 100)
		return e.Sync(r)
	})
	out := call("house", "draw", map[string]any{"tid": 1, "useItem": 163001, "count": 1}, true)
	data := out.Response.Data.(map[string]any)
	params := data["params"].([]int64)
	if len(params) != 1 || cfg.Get("Item", params[0]).N("quality") != 5 || data["counts"].([]int64)[0] != 50 {
		t.Fatalf("guarantee mismatch: %v", data)
	}
	call("giant", "oneKeyStarUp", map[string]any{"tidList": []any{int64(102001)}}, true)
	if gameplay.Get(load(), gameplay.Key(8022, 102001)) != 2 || gameplay.Get(load(), gameplay.Key(13005, 112001)) != 3 {
		t.Fatal("batch stars did not consume exact affordable levels")
	}
	call("giant", "oneKeyStarUp", map[string]any{"tidList": []any{int64(102001), int64(102001)}}, false)
	prefs := []any{gameplay.Key(12300, 1), true, gameplay.Key(14300, 1), true, gameplay.Key(13300, 1), int64(163001), int64(10030), true, int64(14030), true}
	call("role", "updateDt", prefs, true)
	call("role", "updateDt", []any{int64(1107), int64(101), int64(6107), int64(1), int64(7107), int64(1)}, true)
	call("role", "updateDt", []any{int64(1107), int64(999999)}, false)
	call("role", "updateDt", []any{int64(6107), int64(-1)}, false)
	call("role", "updateDt", []any{gameplay.Key(1107, 1), int64(101)}, false)
	if gameplay.Get(load(), 1107) != 101 || gameplay.Get(load(), 6107) != 1 || gameplay.Get(load(), 7107) != 1 {
		t.Fatal("mastery UI preferences not preserved")
	}
	call("role", "updateDt", []any{int64(17300), true}, false)
	call("role", "updateDt", []any{gameplay.Key(13300, 1), int64(101000)}, false)
	call("role", "updateDt", []any{gameplay.Key(12300, 999), true}, false)
	call("role", "updateDt", []any{int64(15030), int64(999)}, false)
	call("mission", "startOneKey", map[string]any{}, true)
	r := load()
	if gameplay.Get(r, 5030) != gameplay.Get(r, 1030) || gameplay.Get(r, 6030) != 0 || gameplay.Get(r, 7030) != 0 || gameplay.Get(r, 8030) != 0 {
		t.Fatal("one key counters not reset")
	}
	store.Close()
	store = open()
	ctx.Store = store
	r = load()
	if gameplay.Get(r, 2014) != 1 {
		t.Fatal("river completion lost after reopen")
	}
	if gameplay.Get(r, gameplay.Key(6010, 30)) != 4 || gameplay.Get(r, gameplay.Key(23010, 30)) != 1 {
		t.Fatal("choice completion lost after reopen")
	}
	if gameplay.Get(r, gameplay.Key(12300, 1)) != 1 || gameplay.Get(r, 14030) != 1 || gameplay.Get(r, gameplay.Key(8022, 102001)) != 2 || gameplay.Get(r, gameplay.Key(8300, 1)) != 200 {
		t.Fatal("completion data lost after reopen")
	}
	change(func(r *storage.Role) error { r.Set(gameplay.Key(8300, 1), 399); return nil })
	out = call("house", "adDraw", map[string]any{"tid": 1}, true)
	params = out.Response.Data.(map[string]any)["params"].([]int64)
	if len(params) != 1 || cfg.Get("Item", params[0]).N("quality") != 5 {
		t.Fatal("ad bypassed guarantee")
	}
	var hidden gameconfig.Row
	for _, row := range cfg.Tables["HouseItem"] {
		if row.N("banType") != 0 {
			hidden = row
			break
		}
	}
	if hidden == nil {
		t.Fatal("hidden furniture fixture unavailable")
	}
	call("house", "itemActive", map[string]any{"tid": hidden.N("tid")}, false)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(13005, hidden.N("piece")), 1000); return nil })
	call("house", "itemActive", map[string]any{"tid": hidden.N("tid")}, true)
	if gameplay.Get(load(), gameplay.Key(1300, hidden.N("tid"))) != 1 {
		t.Fatal("owned hidden furniture not activated")
	}
}
