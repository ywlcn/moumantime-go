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

func TestGiantEquipmentGodhoodSkinTransactions(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		s, e := storage.New(dir)
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, e = storage.OpenConfig(path)
		}
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	store := open()
	defer func() { store.Close() }()
	engine := &gameplay.Engine{Config: cfg, Now: time.Now}
	account := fmt.Sprintf("giant-development-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	reg := game.New(&message.Context{Engine: engine, Store: store, Initialize: user.Initial}).Registry
	sess := &message.Session{Account: account, Authenticated: true}
	change := func(f func(*storage.Role)) {
		t.Helper()
		_, e := store.Transaction(account, init, func(r *storage.Role) error { f(r); return nil })
		if e != nil {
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
	call := func(op string, data map[string]any, success bool) message.Result {
		t.Helper()
		v, e := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: "giant", Operation: op, Data: data})
		if e != nil {
			t.Fatal(e)
		}
		if (v.Response.Code == nil) != success {
			t.Fatalf("%s response: %v", op, v.Response.Code)
		}
		return v
	}
	get := func(attr, id int64) int64 { return gameplay.Get(load(), gameplay.Key(attr, id)) }
	change(func(r *storage.Role) {
		for _, id := range []int64{102037, 102079, 102005, 102102} {
			r.Set(gameplay.Key(1022, id), 1)
			r.Set(gameplay.Key(2022, id), 10)
			r.Set(gameplay.Key(8022, id), 1)
		}
		r.Set(gameplay.Key(13005, 110233), 1000000)
		r.Set(gameplay.Key(13005, 121005), 3)
		r.Set(gameplay.Key(13005, 101059), 100000)
		r.Set(gameplay.Key(13005, 101060), 10000)
	})
	call("equipLv", map[string]any{"tid": 102037}, true)
	if get(21022, 102037) != 2 {
		t.Fatal("seal did not start at level 1")
	}
	call("equipUnlock", map[string]any{"tid": 102037}, true)
	call("equipUnlock", map[string]any{"tid": 102037}, true)
	if get(21022, 102037) != 2 {
		t.Fatal("repeated unlock changed the seal level")
	}
	call("equipLv", map[string]any{"tid": 102037}, true)
	if get(21022, 102037) != 3 {
		t.Fatal("equipment level missing")
	}
	call("equipLink", map[string]any{"tid": 102037, "linkTid": 102005}, true)
	call("equipUnlock", map[string]any{"tid": 102079}, true)
	call("equipLink", map[string]any{"tid": 102079, "linkTid": 102037}, false)
	if get(22022, 102079) != 0 {
		t.Fatal("cycle refusal mutated state")
	}
	before := get(4099, 102005)
	call("skinLevelUp", map[string]any{"tid": 10200502}, true)
	if get(4099, 102005) <= before {
		t.Fatal("skin did not affect combat attack")
	}
	call("dress", map[string]any{"tid": 10200502}, true)
	if get(19022, 102005) != 1 {
		t.Fatal("skin index missing")
	}
	call("changeDefaultSkin", map[string]any{"tid": 102005}, true)
	call("dress", map[string]any{"tid": 10200602}, false)
	change(func(r *storage.Role) { r.Set(gameplay.Key(13005, 121005), 0) })
	call("skinLevelUp", map[string]any{"tid": 10200502}, false)
	if get(18022, 10200502) != 1 {
		t.Fatal("insufficient skin material committed")
	}
	call("godhoodUp", map[string]any{"tid": 102102, "count": 11}, false)
	for i := 0; i < 3; i++ {
		call("godhoodUp", map[string]any{"tid": 102102, "count": 10}, true)
	}
	if get(46022, 102102) != 30 {
		t.Fatal("godhood level missing")
	}
	call("godhoodUp", map[string]any{"tid": 102102, "count": 1}, false)
	call("godhoodPromote", map[string]any{"tid": 102102}, false)
	call("godhoodEngravingUp", map[string]any{"tid": 102102}, true)
	// Exercise real combat settlement with a configured high-level isolated team.
	change(func(r *storage.Role) {
		r.Set(gameplay.Key(2022, 102102), 500)
		r.Set(gameplay.Key(8022, 102102), 20)
		r.Set(gameplay.Key(1024, 1), 102102)
	})
	for i := 0; i < 4; i++ {
		call("godhoodFight", map[string]any{"tid": 102102}, true)
	}
	if get(48022, 102102) != 4 {
		t.Fatal("demon fights did not advance")
	}
	call("godhoodFight", map[string]any{"tid": 102102}, false)
	call("godhoodPromote", map[string]any{"tid": 102102}, true)
	call("godhoodPromote", map[string]any{"tid": 102102}, false)
	change(func(r *storage.Role) {
		r.Set(gameplay.Key(13005, 146000), 100)
		r.Set(gameplay.Key(13005, 146001), 100)
		r.Set(gameplay.Key(13005, 146002), 100)
		r.Set(gameplay.Key(13005, 146003), 100)
		r.Set(gameplay.Key(13005, 101000), 1000)
	})
	wine := int64(0)
	for _, row := range cfg.Tables["GiveWineType"] {
		if row.N("soldier_type") == cfg.Get("Giant", 102005).N("soldier_type") {
			wine = row.N("tid")
		}
	}
	call("giveWine", map[string]any{"tid": 102005, "item": wine}, true)
	if get(26022, 102005) != 1 {
		t.Fatal("wine level missing")
	}
	call("resetWine", map[string]any{"tid": 102005}, true)
	currency := get(13005, 101000)
	call("resetWine", map[string]any{"tid": 102005}, true)
	if get(26022, 102005) != 0 || get(13005, 101000) != currency {
		t.Fatal("repeat wine reset charged twice")
	}
	change(func(r *storage.Role) { r.Set(gameplay.Key(1022, 102088), 1); r.Set(gameplay.Key(13005, 158001), 100) })
	call("nodeActive", map[string]any{"tid": 1020880102}, false)
	call("nodeActive", map[string]any{"tid": 1020880101}, true)
	costLeft := get(13005, 158001)
	call("nodeActive", map[string]any{"tid": 1020880101}, true)
	if get(13005, 158001) != costLeft {
		t.Fatal("duplicate node charged twice")
	}
	call("nodeActive", map[string]any{"tid": 1020880102}, true)
	store.Close()
	store = open()
	if get(47022, 102102) != 2 || get(48022, 102102) != 0 || get(50022, 102102) != 1 || get(18022, 10200502) != 1 || get(22022, 102037) != 102005 {
		t.Fatal("reopen lost development state")
	}
}
