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

func TestLycheeRoomConcurrentDonationRollbackReopen(t *testing.T) { testLycheeRoomAdapter(t, false) }
func TestLycheeRoomProductionRegisterHandlers(t *testing.T)       { testLycheeRoomAdapter(t, true) }
func testLycheeRoomAdapter(t *testing.T, formal bool) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 11, 0, 0, 0, time.FixedZone("UTC+8", 28800))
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
		r.Set(gameplay.Key(13005, 100007), 120000)
		r.Set(gameplay.Key(13005, 170012), 2)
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

	regFor := func(store *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
		if formal {
			m.RegisterHandlers(reg)
		} else {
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
	wires := map[string]any{}
	result := call(ra, "enter", map[string]any{"index": 0, "enterFlag": true})
	if result.Response.Code != nil {
		t.Fatal(result.Response)
	}
	wires["enter"] = result.Response.Data
	if r := call(ra, "selectLine", int64(1)); r.Response.Code != nil {
		t.Fatal(r.Response)
	}
	if r := call(ra, "selectLine", int64(1)); r.Response.Code == nil {
		t.Fatal("duplicate selection accepted")
	}
	var wg sync.WaitGroup
	var success atomic.Int64
	start := make(chan struct{})
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			r := call(reg, "donate", map[string]any{"type": 1, "count": 1})
			if r.Response.Code == nil {
				success.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if success.Load() != 10 {
		t.Fatal("limit not atomic", success.Load())
	}
	r := call(rb, "donate", map[string]any{"type": 2, "count": 2})
	if r.Response.Code != nil {
		t.Fatal(r.Response)
	}
	wires["donate"] = r.Response.Data
	if r = call(ra, "donate", map[string]any{"type": 2, "count": 1}); r.Response.Code == nil {
		t.Fatal("insufficient assets accepted")
	}
	r = call(rb, "donateBaseData", nil)
	if r.Response.Code != nil {
		t.Fatal(r.Response)
	}
	wires["base"] = r.Response.Data
	value := r.Response.Data.(map[string]any)
	if value["exp"] != int64(500) || value["donateCnt"] != int64(10) {
		t.Fatal(value)
	}
	saved, err := b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(13005, 100007)) != 20000 || gameplay.Get(saved, gameplay.Key(13005, 170012)) != 0 || gameplay.Get(saved, gameplay.Key(13005, 101000)) != 16 {
		t.Fatal("asset conservation failed")
	}
	if r = call(ra, "exitRoom", nil); r.Response.Code != nil {
		t.Fatal(r.Response)
	}
	shared, err := b.LoadOrCreate(worldAccount, func() *storage.Role { v := lycheeWorldInitial(); v.Account = worldAccount; return v })
	if err != nil {
		t.Fatal(err)
	}
	rooms, err := gameplay.ReadLycheeRooms(shared)
	if err != nil {
		t.Fatal(err)
	}
	room := rooms.Servers[gameplay.Get(actor, 1061)].Unions[7654321]
	if room.Players[actor.ID].InRoom || room.Exp != 500 || room.LineID != 1 {
		t.Fatal(room)
	}
	if out := os.Getenv("SHIGUANG_LYCHEE_ROOM_FIXTURE"); out != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	// Reopening a local store or fresh DB handle must preserve both actor and world.
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" || formal {
		a.Close()
	}
	c := open()
	defer c.Close()
	rc := regFor(c)
	r = call(rc, "donateBaseData", nil)
	if r.Response.Code != nil || r.Response.Data.(map[string]any)["exp"] != int64(500) {
		t.Fatal("reopen", r.Response)
	}
	savedNow := now
	now = time.Date(2026, 10, 25, 13, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	race := call(rc, "enter", map[string]any{"index": 0, "enterFlag": true})
	if race.Response.Code != nil {
		t.Fatal("race enter", race.Response)
	}
	line := race.Response.Data.(map[string]any)["unionInfoList"].([]any)[0].(map[string]any)["lineInfo"].(map[string]any)
	if line["distance"].(float64) <= 0 || line["leftLyChee"].(int64) <= 0 {
		t.Fatal("car did not move", line)
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_RACE_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"nowSec": now.Unix(), "line": line}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = savedNow
	now = now.Add(7 * 24 * time.Hour)
	r = call(rc, "donateBaseData", nil)
	if r.Response.Code != nil || r.Response.Data.(map[string]any)["exp"] != int64(0) || r.Response.Data.(map[string]any)["donateCnt"] != int64(0) {
		t.Fatal("round isolation", r.Response)
	}
}
