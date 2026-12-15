package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLycheeBoostConcurrentEffectsRollbackAndReopen(t *testing.T) {
	testLycheeBoostAdapter(t, false)
}
func TestLycheeBoostOfficialHandlers(t *testing.T) { testLycheeBoostAdapter(t, true) }
func testLycheeBoostAdapter(t *testing.T, formal bool) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 13, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" && !formal {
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && !formal {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("lychee-base-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	actor, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 6140), true)
		r.Set(1052, 7654321)
		r.Set(gameplay.Key(13005, 170002), 10)
		r.Set(gameplay.Key(13005, 170001), 2)
		r.Set(gameplay.Key(13005, 101000), 0)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Isolated ledger names preserve production fixture independence even when a
	// real DB is selected by the parent. Both real stores share this exact world.
	worldAccount := fmt.Sprintf("\x00test/lychee/%d", time.Now().UnixNano())
	unionWorld := worldAccount + "/union"
	if formal {
		worldAccount = lycheeWorldAccount
		unionWorld = unionAccount
	}
	unionInit := func() *storage.Role {
		return &storage.Role{ID: 9000000000765, Account: unionWorld, Attributes: map[string]any{}}
	}
	_, err = a.Transaction(unionWorld, unionInit, func(r *storage.Role) error {
		registry := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{7654321: {ID: 7654321, Leader: actor.ID, Created: now.Add(-40 * 24 * time.Hour).Unix(), Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: account, Job: 1, Joined: now.Add(-40 * 24 * time.Hour).Unix()}}}}}
		raw, er := json.Marshal(registry)
		if er != nil {
			return er
		}
		r.Data = map[string]json.RawMessage{"unions": raw}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	otherAccount := account + "-opponent"
	other, err := a.Transaction(otherAccount, func() *storage.Role { return user.Initial(otherAccount) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6140), true); r.Set(1052, 7654322); return nil })
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Transaction(unionWorld, unionInit, func(r *storage.Role) error {
		registry, er := gameplay.ReadUnions(r)
		if er != nil {
			return er
		}
		registry.Guilds[7654322] = &gameplay.UnionData{ID: 7654322, Leader: other.ID, Created: now.Add(-40 * 24 * time.Hour).Unix(), Members: map[int64]gameplay.UnionMember{other.ID: {ID: other.ID, Account: otherAccount, Job: 1, Joined: now.Add(-40 * 24 * time.Hour).Unix()}}}
		raw, er := json.Marshal(registry)
		if er != nil {
			return er
		}
		r.Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	contexts := []*message.Context{}
	regFor := func(store *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
		contexts = append(contexts, ctx)
		m := &Module{Context: ctx}
		if formal {
			m.RegisterHandlers(reg)
		} else {
			m.registerLycheeBoostWorld(reg, worldAccount, unionWorld, unionInit)
			m.registerLycheeRoomWorld(reg, worldAccount, unionWorld, unionInit)
		}
		return reg
	}
	ra, rb := regFor(a), regFor(b)
	session := &message.Session{Account: account, RoleID: actor.ID, Authenticated: true}
	call := func(reg *message.Registry, op string, data any) message.Result {
		out, er := reg.Dispatch(session, proto.Request{Sequence: 101, Module: "lychee", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	before := call(ra, "enter", map[string]any{"index": 0, "enterFlag": true})
	if before.Response.Code != nil {
		t.Fatal(before.Response)
	}
	beforeLine := before.Response.Data.(map[string]any)["unionInfoList"].([]any)[0].(map[string]any)["lineInfo"]
	var wg sync.WaitGroup
	var success atomic.Int64
	start := make(chan struct{})
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			r := ra
			if i%2 == 1 {
				r = rb
			}
			out := call(r, "speedUp", map[string]any{"itemId": 170002, "cnt": 1})
			if out.Response.Code == nil {
				success.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if success.Load() != 10 {
		t.Fatal("boost debit not atomic", success.Load())
	}
	out := call(ra, "interfere", map[string]any{"itemId": 170001, "cnt": 2, "targetUnionId": int64(7654322)})
	if out.Response.Code != nil {
		t.Fatal(out.Response)
	}
	award := out.Response.Data
	if out = call(rb, "interfere", map[string]any{"itemId": 170001, "cnt": 1, "targetUnionId": int64(7654321)}); out.Response.Code == nil {
		t.Fatal("self interference accepted")
	}
	if out = call(rb, "speedUp", map[string]any{"itemId": 170001, "cnt": 1}); out.Response.Code == nil {
		t.Fatal("wrong item accepted")
	}
	info := call(rb, "getPlayerSpeedInfo", actor.ID)
	if info.Response.Code != nil {
		t.Fatal(info.Response)
	}
	list := info.Response.Data.(map[string]any)["speedUpItemList"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["cnt"] != int64(10) {
		t.Fatal("boost counts", list)
	}
	if out = call(rb, "getPlayerSpeedInfo", int64(999)); out.Response.Code == nil {
		t.Fatal("invented participant accepted")
	}
	saved, err := b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(13005, 170002)) != 0 || gameplay.Get(saved, gameplay.Key(13005, 170001)) != 0 || gameplay.Get(saved, gameplay.Key(13005, 101000)) != 12 {
		t.Fatal("boost asset conservation")
	}
	notices := []any{}
	for _, ctx := range contexts {
		for _, push := range ctx.Drain(&message.Session{Account: otherAccount, RoleID: other.ID, Authenticated: true}) {
			if push.OpCode == 61130101 {
				notices = append(notices, push.Data)
			}
		}
	}
	if len(notices) != 11 {
		t.Fatal("group notifications missing", len(notices))
	}
	now = now.Add(time.Minute)
	after := call(rb, "enter", map[string]any{"index": 0, "enterFlag": false})
	if after.Response.Code != nil {
		t.Fatal(after.Response)
	}
	lines := after.Response.Data.(map[string]any)["unionInfoList"].([]any)
	for _, raw := range lines {
		union := raw.(map[string]any)
		line := union["lineInfo"].(map[string]any)
		baseline, er := e.LycheeRaceLine(line["lineId"].(int64), 0, time.Date(2026, 10, 25, 12, 0, 0, 0, time.FixedZone("UTC+8", 28800)).Unix(), now.Unix())
		if er != nil {
			t.Fatal(er)
		}
		diff := line["distance"].(float64) - baseline["distance"].(float64)
		want := float64(12000)
		if union["unionId"] == int64(7654322) {
			want = -900
		}
		if diff != want {
			t.Fatal("buff not applied to authoritative movement", union["unionId"], diff, want)
		}
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_BOOST_FIXTURE"); p != "" && !formal {
		raw, er := json.MarshalIndent(map[string]any{"beforeLine": beforeLine, "after": after.Response.Data, "notices": notices, "info": info.Response.Data, "award": award, "nowSec": now.Unix()}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" || formal {
		a.Close()
	}
	c := open()
	defer c.Close()
	rc := regFor(c)
	info = call(rc, "getPlayerSpeedInfo", actor.ID)
	if info.Response.Code != nil || info.Response.Data.(map[string]any)["speedUpItemList"].([]any)[0].(map[string]any)["cnt"] != int64(10) {
		t.Fatal("reopen lost boosts")
	}
	now = now.Add(7 * 24 * time.Hour)
	info = call(rc, "getPlayerSpeedInfo", actor.ID)
	if info.Response.Code != nil || len(info.Response.Data.(map[string]any)["speedUpItemList"].([]any)) != 0 {
		t.Fatal("old round boost count leaked")
	}
}
