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

func TestRunMaAgeConcurrentTransactionAndQuery(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		s, err := storage.New(dir)
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	defer a.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	stamp := time.Now().UnixNano()
	account := fmt.Sprintf("night-runma-%d", stamp)
	server := stamp%1000000000000 + 3000000000000
	var level int64
	for _, row := range cfg.Tables["Leader"] {
		if row.N("leader_age")/100 == 2 && row.N("tid") > level {
			level = row.N("tid")
		}
	}
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(1061, server)
		r.Set(5001, level)
		r.Set(1007, 2)
		r.Set(14001, 1000000000)
		r.Set(1030, 99999900)
		r.Set(gameplay.Key(13005, 100000), 1000000000)
		r.Set(gameplay.Key(13005, 100021), 1000000000)
		for _, tech := range cfg.Tables["Tech"] {
			r.Set(gameplay.Key(1012, tech.N("tid")), 1)
		}
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan message.Result, 2)
	errs := make(chan error, 2)
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg := game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: e}).Registry
			res, err := reg.Dispatch(&message.Session{Authenticated: true, Account: account, RoleID: r.ID}, proto.Request{Sequence: 1, Module: "leader", Operation: "ageUp"})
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
	success := 0
	for res := range results {
		if res.Response.Code == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatal("duplicate advance", success)
	}
	c := open()
	defer c.Close()
	loaded, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, 5001) != level+1 || gameplay.Get(loaded, 1007) != 3 {
		t.Fatal("advance lost")
	}
	reg := game.New(&message.Context{Store: c, Initialize: user.Initial, Engine: e}).Registry
	session := &message.Session{Authenticated: true, Account: account, RoleID: r.ID}
	for _, cursor := range []any{"0", int64(0), int64(1)} {
		out, err := reg.Dispatch(session, proto.Request{Sequence: 2, Module: "runMa", Operation: "getInfoList", Data: map[string]any{"startIdx": cursor}})
		if err != nil {
			t.Fatal(err)
		}
		if cursor == "0" {
			if out.Response.Code == nil {
				t.Fatal("string cursor accepted")
			}
			continue
		}
		if out.Response.Code != nil {
			t.Fatal(out.Response.Code)
		}
		want := 1
		if cursor == int64(1) {
			want = 0
		}
		if len(out.Response.Data.([]any)) != want {
			t.Fatal("history or cursor", out.Response.Data)
		}
	}
	scope, _ := e.ChatScope(loaded, "6-")
	room, err := c.LoadOrCreate(scope, func() *storage.Role { return gameplay.ChatInitial(scope) })
	if err != nil {
		t.Fatal(err)
	}
	_, last, err := e.RunMaList(room, 0)
	if err != nil || last != 1 {
		t.Fatal("announcement duplicated", last, err)
	}
}
