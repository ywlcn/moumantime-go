package game_test

import (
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

func TestCeremonyRegisteredConcurrentSeatAndPreferences(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC) }}}
	reg := game.New(ctx).Registry
	sessions := map[string]*message.Session{}
	for _, account := range []string{"cere-owner", "cere-a", "cere-b"} {
		r, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 168), true)
			r.Set(gameplay.Key(13005, 110196), 2)
			r.Set(gameplay.Key(13005, 110197), 2000000)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		sessions[account] = &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	}
	call := func(account, module, op string, data any, ok bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(sessions[account], proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s.%s code=%v err=%v", module, op, out.Response.Code, err)
		}
		return out
	}
	call("cere-owner", "ceremony", "start", map[string]any{"itemCount": "1"}, false)
	servers := call("cere-owner", "crossInfo", "getCrossSysSidList", uint16(168), true).Response.Data.([]int64)
	if len(servers) != 1 || servers[0] != 1 {
		t.Fatalf("local server list=%v", servers)
	}
	call("cere-owner", "crossInfo", "getCrossSysSidList", "168", false)
	call("cere-owner", "crossInfo", "getCrossSysSidList", int64(99999999), false)
	out := call("cere-owner", "ceremony", "start", map[string]any{"itemCount": uint8(1)}, true)
	id := out.Response.Data.(map[string]any)["roomId"].(int64)
	call("cere-a", "ceremony", "getRoomList", map[string]any{"lastId": nil, "prev": false, "free": false, "sameUnion": false, "getMyCeremony": true}, true)
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	failures := make(chan error, 2)
	for _, account := range []string{"cere-a", "cere-b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := reg.Dispatch(sessions[account], proto.Request{Sequence: 2, Module: "ceremony", Operation: "join", Data: map[string]any{"roomId": id, "index": uint8(2), "targetId": uint8(0)}})
			if err != nil {
				failures <- err
			}
			results <- out.Response.Code == nil
		}()
	}
	wg.Wait()
	close(results)
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	success := 0
	for ok := range results {
		if ok {
			success++
		}
	}
	if success != 1 {
		t.Fatal("simultaneous seat acquisition", success)
	}
	call("cere-owner", "ceremony", "getRoomInfo", map[string]any{"roomId": id}, true)
	call("cere-owner", "role", "updateDt", []any{int64(5109), true}, false)
	call("cere-owner", "role", "updateDt", []any{int64(6109), true}, false)
	setDrawCount := func(n int64) {
		t.Helper()
		_, err := s.Transaction("cere-owner", nil, func(r *storage.Role) error { r.Set(7109, n); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	setDrawCount(10)
	call("cere-owner", "role", "updateDt", []any{int64(5109), true}, true)
	call("cere-owner", "role", "updateDt", []any{int64(6109), true}, false)
	setDrawCount(20)
	call("cere-owner", "role", "updateDt", []any{int64(5109), true, int64(6109), true}, true)
	call("cere-owner", "role", "updateDt", []any{gameplay.Key(6109, 1), true}, false)
	call("cere-owner", "role", "updateDt", []any{int64(6109), int64(2)}, false)
	out = call("cere-owner", "ceremony", "draw", nil, true)
	if len(out.Response.Data.([]int64)) != 10 {
		t.Fatal("ten-draw preference not consumed")
	}
	call("cere-owner", "ceremony", "settle", nil, true)
	call("cere-owner", "ceremony", "getEnemies", nil, true)
	call("cere-owner", "ceremony", "getDefendRecord", nil, true)
	call("cere-owner", "ceremony", "getRecord", map[string]any{"roomId": id}, true)
	call("cere-owner", "ceremony", "gainAdAward", nil, true)
}
