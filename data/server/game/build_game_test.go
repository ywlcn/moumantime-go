package game_test

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestBuildGameResultRewardConcurrentAndReload(t *testing.T) {
	dir, file := t.TempDir(), os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file == "" {
			s, err = storage.New(dir)
		} else {
			s, err = storage.OpenConfig(file)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if file != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("build-game-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	engine := &gameplay.Engine{Config: cfg}
	call := func(s *storage.Store, module, op string, data any) (message.Result, error) {
		reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: engine}).Registry
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
	}
	check := func(module, op string, data any, success bool) {
		t.Helper()
		out, err := call(a, module, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s.%s %v code=%v err=%v", module, op, data, out.Response.Code, err)
		}
	}
	seed := func(mod, build int64) {
		t.Helper()
		_, err := a.Transaction(account, initial, func(p *storage.Role) error {
			p.Set(gameplay.Key(2004, 8017), mod)
			p.Set(gameplay.Key(3020, 402), build)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	load := func(s *storage.Store) *storage.Role {
		p, err := s.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	id := int64(402001)
	finish := func(win bool) any { return map[string]any{"tid": id, "win": win} }
	reward := map[string]any{"tid": id}
	seed(0, 1)
	check("buildGame", "finish", finish(true), false)
	seed(1, 0)
	check("buildGame", "finish", finish(true), false)
	seed(1, 1)
	for _, data := range []any{nil, map[string]any{"tid": id}, map[string]any{"tid": id, "win": 1}, map[string]any{"tid": -1, "win": true}, map[string]any{"tid": id, "win": true, "reward": 999}} {
		check("buildGame", "finish", data, false)
	}
	check("buildGame", "receiveReward", reward, false)
	check("buildGame", "finish", finish(false), true)
	check("buildGame", "receiveReward", reward, false)
	check("role", "updateDt", []any{gameplay.Key(1318, id), true}, false)
	check("role", "updateDt", []any{gameplay.Key(2318, id), true}, false)
	check("role", "updateDt", []any{gameplay.Key(3318, id), true}, true)
	check("role", "updateDt", []any{gameplay.Key(3318, id), false}, false)
	check("role", "updateDt", []any{gameplay.Key(3318, 999), true}, false)
	coinKey, woodKey := gameplay.Key(13005, 101000), gameplay.Key(13005, 100001)
	before := load(a)
	coins, wood := gameplay.Get(before, coinKey), gameplay.Get(before, woodKey)
	check("buildGame", "finish", finish(true), true)
	check("buildGame", "finish", finish(false), true)
	if p := load(a); gameplay.Get(p, gameplay.Key(1318, id)) != 1 || gameplay.Get(p, coinKey) != coins {
		t.Fatal("loss rewound win or completion granted reward")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, s := range []*storage.Store{a, b} {
		wg.Add(1)
		go func(s *storage.Store) {
			defer wg.Done()
			out, err := call(s, "buildGame", "receiveReward", reward)
			if err == nil && out.Response.Code != nil {
				err = fmt.Errorf("reward refused: %v", out.Response.Code)
			}
			errs <- err
		}(s)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	c := open()
	defer c.Close()
	p := load(c)
	if gameplay.Get(p, coinKey) != coins+10 || gameplay.Get(p, woodKey) != wood+80000 || gameplay.Get(p, gameplay.Key(2318, id)) != 1 || gameplay.Get(p, gameplay.Key(3318, id)) != 1 {
		t.Fatal("duplicate reward or lost persisted state")
	}
	check("buildGame", "receiveReward", reward, true)
	if gameplay.Get(load(a), coinKey) != coins+10 {
		t.Fatal("retry duplicated reward")
	}
}

func TestBuildGameAllConfiguredStages(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	if len(cfg.Tables["BuildGame"]) != 60 {
		t.Fatal("unexpected recovered stage count")
	}
	for _, row := range cfg.Tables["BuildGame"] {
		t.Run(fmt.Sprint(row.N("tid")), func(t *testing.T) {
			r := user.Initial("build-game-stage")
			id, build := row.N("tid"), row.N("type")
			r.Set(gameplay.Key(2004, cfg.Get("BuildGameType", build).N("mod")), 1)
			r.Set(gameplay.Key(3020, build), 1)
			level := int64(15)
			if cons := row.A("unlock_con"); len(cons) > 0 {
				_, args := gameplay.Args(cons[0])
				level = gameconfig.Number(args[0])
				r.Set(gameplay.Key(2020, build), level-1)
				if e.FinishBuildGame(r, id, true) == nil {
					t.Fatal("stage gate bypassed")
				}
			}
			r.Set(gameplay.Key(2020, build), level)
			if err := e.FinishBuildGame(r, id, true); err != nil {
				t.Fatal(err)
			}
			award, err := e.ReceiveBuildGameReward(r, id)
			if err != nil || len(award.IDs) == 0 {
				t.Fatalf("reward unavailable: %v", err)
			}
			if gameplay.Get(r, gameplay.Key(2318, id)) != 1 {
				t.Fatal("claim marker missing")
			}
			award, err = e.ReceiveBuildGameReward(r, id)
			if err != nil || len(award.IDs) != 0 {
				t.Fatal("repeat granted reward")
			}
		})
	}
}
