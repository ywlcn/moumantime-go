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

func TestEmbassyRoutesConcurrentCostsAndReload(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	var level int64
	for _, row := range cfg.Tables["Leader"] {
		if row.N("leader_age") == 501 {
			level = row.N("tid")
			break
		}
	}
	giant := cfg.Tables["Giant"][0].N("tid")
	stamp := time.Now().UnixNano()
	server := stamp%1000000000000 + 4000000000000
	accounts := []string{fmt.Sprintf("night-envoy-a-%d", stamp), fmt.Sprintf("night-envoy-b-%d", stamp), fmt.Sprintf("night-envoy-c-%d", stamp)}
	roles := []*storage.Role{}
	for _, name := range accounts {
		r, err := a.Transaction(name, func() *storage.Role { return user.Initial(name) }, func(r *storage.Role) error {
			r.Set(1061, server)
			r.Set(5001, level)
			r.Set(gameplay.Key(2004, 5032), 1)
			r.Set(gameplay.Key(1022, giant), 1)
			r.Set(gameplay.Key(2022, giant), 1)
			r.Set(gameplay.Key(8022, giant), 101)
			r.Set(gameplay.Key(13005, 101000), 1000)
			r.Set(gameplay.Key(13005, 110270), 2)
			return e.Sync(r)
		})
		if err != nil {
			t.Fatal(err)
		}
		roles = append(roles, r)
	}
	for i, name := range accounts {
		_, err := a.Transaction(name, func() *storage.Role { return user.Initial(name) }, func(r *storage.Role) error {
			for j, peer := range roles {
				if i != j {
					r.Set(gameplay.Key(11067, peer.ID), 1)
					r.Set(gameplay.Key(12067, peer.ID), 1)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	reg := func(store *storage.Store) *message.Registry {
		return game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: e}).Registry
	}
	regs := []*message.Registry{reg(a), reg(b)}
	call := func(registry *message.Registry, who int, op string, args map[string]any, ok bool) message.Result {
		t.Helper()
		out, err := registry.Dispatch(&message.Session{Account: accounts[who], RoleID: roles[who].ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "embassy", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatal(op, out.Response.Code, err)
		}
		return out
	}
	foreignName := fmt.Sprintf("night-envoy-foreign-%d", stamp)
	foreign, err := a.Transaction(foreignName, func() *storage.Role { return user.Initial(foreignName) }, func(r *storage.Role) error {
		r.Set(1061, server+1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Transaction(accounts[0], func() *storage.Role { return user.Initial(accounts[0]) }, func(r *storage.Role) error {
		for id := int64(99887600); id < 99887720; id++ {
			r.Set(gameplay.Key(11067, id), 1)
		}
		for _, id := range []int64{99887766, roles[0].ID, foreign.ID} {
			r.Set(gameplay.Key(11067, id), 1)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	relations := call(regs[0], 0, "relationList", nil, true).Response.Data.([]any)
	if len(relations) != 2 {
		t.Fatalf("relation list must retain two valid peers, got %v", relations)
	}
	for _, raw := range relations {
		id := gameconfig.Number(raw.(map[string]any)["otherPlayerId"])
		if id != roles[1].ID && id != roles[2].ID {
			t.Fatal("missing, self or foreign role leaked", id)
		}
	}
	stored, err := a.LoadOrCreate(accounts[0], func() *storage.Role { return user.Initial(accounts[0]) })
	if err != nil || gameplay.Get(stored, gameplay.Key(11067, 99887766)) != 1 {
		t.Fatal("read filtering must preserve historical references", err)
	}
	requestArgs := map[string]any{"otherPlayerId": float64(roles[1].ID)}
	call(regs[0], 0, "enterOtherRoom", requestArgs, true)
	if _, ok := requestArgs["otherPlayerId"].(float64); !ok {
		t.Fatal("handler mutated caller-owned request parameters")
	}
	call(regs[0], 0, "enterMyRoom", map[string]any{"clearPropData": true}, true)
	call(regs[0], 0, "unlockSeat", map[string]any{"seatId": "6"}, false)
	race := func(who int, op string, args map[string]any, want int) {
		t.Helper()
		var wg sync.WaitGroup
		results := make(chan message.Result, 2)
		errs := make(chan error, 2)
		for _, registry := range regs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, err := registry.Dispatch(&message.Session{Account: accounts[who], RoleID: roles[who].ID, Authenticated: true}, proto.Request{Sequence: 2, Module: "embassy", Operation: op, Data: args})
				results <- res
				errs <- err
			}()
		}
		wg.Wait()
		close(results)
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		n := 0
		for res := range results {
			if res.Response.Code == nil {
				n++
			}
		}
		if n != want {
			t.Fatal(op, "successes", n, "want", want)
		}
	}
	race(0, "unlockSeat", map[string]any{"seatId": int64(6)}, 2)
	call(regs[0], 0, "apply", map[string]any{"appointPlayerId": roles[1].ID, "myGiantId": giant}, true)
	if len(call(regs[0], 1, "getApplyList", nil, true).Response.Data.([]any)) != 1 {
		t.Fatal("missing incoming")
	}
	race(1, "agreeApply", map[string]any{"fromPlayerId": roles[0].ID, "myGiantId": giant}, 1)
	call(regs[0], 0, "relationList", nil, true)
	call(regs[0], 0, "selectGiantList", nil, true)
	call(regs[0], 0, "enterOtherRoom", map[string]any{"otherPlayerId": roles[1].ID}, true)
	call(regs[0], 0, "changeGiant", map[string]any{"partnerPlayerId": roles[1].ID, "myNewGiant": giant}, true)
	race(0, "writeMessage", map[string]any{"toPlayerId": roles[1].ID, "content": "并发书信验证"}, 2)
	c := open()
	defer c.Close()
	load := func(i int) *storage.Role {
		r, err := c.LoadOrCreate(accounts[i], func() *storage.Role { return user.Initial(accounts[i]) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := load(0)
	peer := load(1)
	if gameplay.Get(r, gameplay.Key(13005, 101000)) != 950 || gameplay.Get(r, gameplay.Key(13005, 110270)) != 1 {
		t.Fatal("double charge")
	}
	state, err := gameplay.ReadEmbassy(peer)
	if err != nil {
		t.Fatal(err)
	}
	rel := state.Relations[r.ID]
	letter := state.Unread[r.ID]
	if len(state.Letters[r.ID]) != 1 || letter == "" {
		t.Fatal("duplicate or missing letter")
	}
	call(regs[0], 1, "readMessage", map[string]any{"otherPlayerId": r.ID, "messageId": letter}, true)
	// Actual client uses a separate build route for envoy removal.
	for _, data := range []map[string]any{
		{"giantTid": rel.Seat*1000000 + rel.Giant.ID},
		{"giantTid": rel.Seat*1000000 + rel.Giant.ID, "buildTid": int64(0)},
	} {
		out, err := regs[0].Dispatch(&message.Session{Account: accounts[1], RoleID: peer.ID, Authenticated: true}, proto.Request{Sequence: 50, Module: "build", Operation: "appointEmbassy", Data: data})
		if err != nil || out.Response.Code != nil {
			t.Fatal("envoy unappoint route", err, out.Response.Code)
		}
	}
	call(regs[0], 1, "messageRecordList", map[string]any{"otherPlayerId": r.ID, "seatId": rel.Seat}, true)
	call(regs[0], 0, "otherMessageRecordList", map[string]any{"roomOwner": peer.ID, "otherPlayerId": r.ID, "seatId": rel.Seat}, true)
	call(regs[0], 2, "otherMessageRecordList", map[string]any{"roomOwner": peer.ID, "otherPlayerId": r.ID, "seatId": rel.Seat}, false)
	call(regs[0], 0, "removeRelation", map[string]any{"otherPlayerId": peer.ID}, true)
	if friend, err := gameplay.EmbassyFriend(load(0), peer.ID); err != nil || friend {
		t.Fatal("relation removal lost", err)
	}
	call(regs[0], 0, "apply", map[string]any{"appointPlayerId": roles[2].ID, "myGiantId": giant}, true)
	call(regs[0], 0, "cancelApply", map[string]any{"appointPlayerId": roles[2].ID}, true)
	call(regs[0], 0, "apply", map[string]any{"appointPlayerId": roles[2].ID, "myGiantId": giant}, true)
	call(regs[0], 2, "rejectApply", map[string]any{"fromPlayerId": int64(0)}, true)
	if len(call(regs[0], 2, "getApplyList", nil, true).Response.Data.([]any)) != 0 {
		t.Fatal("reject all did not clear")
	}
}
