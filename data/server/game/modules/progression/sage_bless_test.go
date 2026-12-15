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

func TestSageBlessActualPlayersConcurrentAndReopen(t *testing.T) { testSageBless(t, false) }
func TestSageBlessOfficialHandlers(t *testing.T)                 { testSageBless(t, true) }
func testSageBless(t *testing.T, formal bool) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	prefix := fmt.Sprintf("sage-bless-%d", time.Now().UnixNano())
	world := "\x00test/" + prefix
	if formal {
		world = sageBlessWorldAccount
	}
	players := []*storage.Role{}
	for i := 0; i < 3; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		r, er := a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 941), true)
			r.Set(gameplay.Key(13005, 101000), 0)
			if i == 0 {
				r.Set(gameplay.Key(12003, 1), now.Add(time.Hour).Unix())
			}
			if i == 2 {
				r.Set(1061, 2)
			}
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		players = append(players, r)
	}
	mk := func(s *storage.Store) *message.Registry {
		r := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		if formal {
			m.RegisterHandlers(r)
		} else {
			m.registerSageBlessWorld(r, world)
		}
		return r
	}
	ra, rb := mk(a), mk(b)
	call := func(reg *message.Registry, player int, op string, data any) message.Result {
		p := players[player]
		r, er := reg.Dispatch(&message.Session{Account: p.Account, RoleID: p.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "sageBless", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return r
	}
	run := func(player int, op string, data any, nonEmpty bool) message.Result {
		var wg sync.WaitGroup
		var n atomic.Int64
		var mu sync.Mutex
		var win message.Result
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				reg := ra
				if i%2 == 1 {
					reg = rb
				}
				out := call(reg, player, op, data)
				if out.Response.Code == nil && (!nonEmpty || len(out.Response.Data.([]any)) > 0) {
					n.Add(1)
					mu.Lock()
					win = out
					mu.Unlock()
				}
			}(i)
		}
		wg.Wait()
		if n.Load() != 1 {
			t.Fatalf("%s successes=%d", op, n.Load())
		}
		return win
	}
	if call(ra, 1, "sendBless", map[string]any{"desc": "actual blessing"}).Response.Code == nil {
		t.Fatal("untitled sender accepted")
	}
	sent := run(0, "sendBless", map[string]any{"desc": "actual blessing"}, false)
	id := sent.Response.Data.(map[string]any)["blessId"].(int64)
	list := call(rb, 1, "getBlessData", nil)
	if list.Response.Code != nil || len(list.Response.Data.(map[string]any)["blessDataList"].([]any)) != 1 {
		t.Fatal("actual blessing absent")
	}
	foreign := call(rb, 2, "getBlessData", nil)
	if len(foreign.Response.Data.(map[string]any)["blessDataList"].([]any)) != 0 || call(rb, 2, "likeBless", map[string]any{"blessId": id}).Response.Code == nil {
		t.Fatal("cross server leakage")
	}
	run(1, "likeBless", map[string]any{"blessId": id}, false)
	like := call(ra, 0, "getLikeCount", map[string]any{"blessId": id})
	if like.Response.Data != int64(1) {
		t.Fatal("not actual like")
	}
	claim := run(1, "gainBless", map[string]any{"blessId": id, "isSkip": false}, false)
	skip := call(ra, 0, "gainBless", map[string]any{"blessId": id, "isSkip": true})
	if skip.Response.Code != nil {
		t.Fatal("skip failed")
	}
	recipient, er := b.LoadOrCreate(players[1].Account, func() *storage.Role { return user.Initial(players[1].Account) })
	if er != nil || gameplay.Get(recipient, gameplay.Key(13005, 101000)) != 10 {
		t.Fatal("claim not once", er)
	}
	now = now.Add(601 * time.Second)
	if call(ra, 1, "gainBless", map[string]any{"blessId": id, "isSkip": false}).Response.Code == nil {
		t.Fatal("expired claim accepted")
	}
	settle := run(0, "settleBless", nil, true)
	entry := settle.Response.Data.([]any)[0].(map[string]any)
	if entry["likeCount"] != 1 || entry["totalBlessCount"] != int64(10) {
		t.Fatal("settlement fabricated", entry)
	}
	sender, er := b.LoadOrCreate(players[0].Account, func() *storage.Role { return user.Initial(players[0].Account) })
	if er != nil || gameplay.Get(sender, gameplay.Key(13005, 101000)) != 1 {
		t.Fatal("sender like reward not once", er)
	}
	if p := os.Getenv("SHIGUANG_SAGE_BLESS_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"sent": sent.Response.Data, "list": list.Response.Data, "like": like.Response.Data, "claim": claim.Response.Data, "settle": settle.Response.Data}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	if a == b {
		a.Close()
	}
	c := open()
	defer c.Close()
	rc := mk(c)
	again := call(rc, 0, "settleBless", nil)
	if again.Response.Code != nil || len(again.Response.Data.([]any)) != 0 {
		t.Fatal("settlement replay after reopen")
	}
	now = now.Add(24 * time.Hour)
	if call(rc, 0, "sendBless", map[string]any{"desc": "expired title"}).Response.Code == nil {
		t.Fatal("expired title accepted")
	}
}
