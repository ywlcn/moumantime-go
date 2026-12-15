package game_test

import (
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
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

func TestCombatTransactions(t *testing.T) {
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
	account := fmt.Sprintf("combat-test-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792580000, 0) }}
	change := func(fn func(*storage.Role) error) {
		t.Helper()
		if _, e := store.Transaction(account, init, fn); e != nil {
			t.Fatal(e)
		}
	}
	load := func() *storage.Role {
		r, e := store.LoadOrCreate(account, init)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	reg := game.New(&message.Context{Engine: engine, Store: store, Initialize: user.Initial}).Registry
	sess := &message.Session{Account: account, Authenticated: true}
	call := func(module, op string, data any, success bool) message.Result {
		t.Helper()
		out, e := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
		if e != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s.%s error %v code %v", module, op, e, out.Response.Code)
		}
		return out
	}
	change(func(r *storage.Role) error {
		for k, v := range map[int64]int64{gameplay.Key(2004, 10): 1, 1030: 101, gameplay.Key(3020, 301): 1, gameplay.Key(2020, 301): 4, gameplay.Key(13005, 100000): 100, gameplay.Key(3020, 201): 1, gameplay.Key(2020, 201): 1, gameplay.Key(13005, 100001): 100000, gameplay.Key(13005, 100002): 100000, gameplay.Key(1022, 102001): 1, gameplay.Key(2022, 102001): 1} {
			r.Set(k, v)
		}
		return engine.Sync(r)
	})
	call("build", "summonSoldier", map[string]any{"buildTid": int64(201), "count": int64(10)}, true)
	if gameplay.Get(load(), gameplay.Key(1021, 1)) != 10 || gameplay.Get(load(), 8021) != 10 {
		t.Fatal("recruitment count mismatch")
	}
	before := gameplay.Get(load(), gameplay.Key(13005, 100001))
	call("build", "summonSoldier", map[string]any{"buildTid": int64(201), "count": int64(100)}, false)
	if gameplay.Get(load(), gameplay.Key(13005, 100001)) != before {
		t.Fatal("refusal spent resources")
	}
	call("mission", "fightNormal", map[string]any{"fightTid": int64(102), "isHeal": false}, false)
	call("mission", "fightNormal", map[string]any{"fightTid": int64(101), "isHeal": false}, true)
	xp := gameplay.Get(load(), gameplay.Key(13005, 100011))
	call("mission", "fightNormal", map[string]any{"fightTid": int64(101), "isHeal": false}, false)
	if gameplay.Get(load(), gameplay.Key(13005, 100011)) != xp {
		t.Fatal("replay awarded XP")
	}
	if gameplay.Get(load(), gameplay.Key(14021, 1)) != 1 {
		t.Fatal("wound attribute mismatch")
	}
	call("build", "healSoldier", map[string]any{"soldierTypes": []any{int64(1)}, "counts": []any{int64(1)}}, true)
	call("build", "soliderLevelUp", map[string]any{"soldierTid": int64(101)}, false)
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(2020, 201), 4)
		r.Set(gameplay.Key(1012, 209), 1)
		r.Set(gameplay.Key(1021, 1), 60)
		r.Set(gameplay.Key(13005, 100003), 100000)
		return nil
	})
	call("build", "soliderLevelUp", map[string]any{"soldierTid": int64(101)}, true)
	call("build", "soliderLevelUp", map[string]any{"soldierTid": int64(101)}, false)
	if gameplay.Get(load(), gameplay.Key(2021, 1)) != 102 {
		t.Fatal("soldier upgrade not persisted")
	}
	call("giant", "setTeamGiant", map[string]any{"teamTidList": []any{int64(1), int64(2)}, "giantTidList": []any{int64(102001), int64(102001)}}, false)
	call("giant", "setTeamGiant", map[string]any{"teamTidList": []any{int64(1)}, "giantTidList": []any{int64(102001)}}, true)
	call("mission", "fightBoss", map[string]any{}, false)
	change(func(r *storage.Role) error { r.Set(1030, 106); r.Set(gameplay.Key(2022, 102001), 100); return nil })
	out := call("mission", "fightBoss", map[string]any{}, true)
	wire, err := msgpack.Marshal(out.Response)
	if err != nil {
		t.Fatal(err)
	}
	var packet map[string]any
	if err = msgpack.Unmarshal(wire, &packet); err != nil {
		t.Fatal(err)
	}
	payload := packet["data"].(map[string]any)["result"].(map[string]any)
	if payload["win"] != true || payload["report"] == nil {
		t.Fatal("client battle wire fields missing")
	}
	if gameplay.Get(load(), 1030) != 201 {
		t.Fatal("boss victory did not advance")
	}
	if gameplay.Get(load(), 7030) < max(int64(1), cfg.Get("MissionChapter", 1).N("power")/5) || gameplay.Get(load(), 8030) < 10 {
		t.Fatal("boss rewards missing from one-key summary")
	}
	call("mission", "fightBoss", map[string]any{}, false)
	if p := os.Getenv("SHIGUANG_COMBAT_REPORT_PATH"); p != "" {
		b, e := json.Marshal(out.Response.Data)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(p, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	change(func(r *storage.Role) error { r.Set(1030, 601); return nil })
	call("mission", "gainChapterReward", nil, true)
	claimed := gameplay.Get(load(), 15030)
	balance := gameplay.Get(load(), gameplay.Key(13005, 100011))
	call("mission", "gainChapterReward", nil, false)
	store.Close()
	store = open()
	r := load()
	if claimed != 5 || gameplay.Get(r, 15030) != 5 || gameplay.Get(r, gameplay.Key(13005, 100011)) != balance || gameplay.Get(r, gameplay.Key(1024, 1)) != 102001 || r.State["battle:last:win"] != 1 {
		t.Fatal("combat persistence or replay mismatch")
	}
}
