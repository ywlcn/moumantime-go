package progression

import (
	"context"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestRocketTimerRestartPeriodAndCancellation(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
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
	s := open()
	defer s.Close()
	p := fmt.Sprintf("rocket-timer-%d", time.Now().UnixNano())
	account, world := p+"a", p+"w"
	server := time.Now().UnixMicro()
	init := func(a string) *storage.Role {
		r := &storage.Role{Account: a, ID: 981411, Attributes: map[string]any{}}
		r.Set(1061, server)
		r.Set(3001, 31)
		r.Set(gameplay.Key(2004, 8034), true)
		r.Set(gameplay.Key(13005, 181003), 1)
		return r
	}
	scope, err := e.RocketNoticeScope(init(account))
	if err != nil {
		t.Fatal(err)
	}
	inits := map[string]func() *storage.Role{world: func() *storage.Role { return rocketTimerWorld(world) }, account: func() *storage.Role { return init(account) }, scope: func() *storage.Role { return gameplay.ChatInitial(scope) }}
	_, err = s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		_, er := e.RocketMakeWithNotice(rs[world], rs[account], rs[scope], "launch", gameplay.RocketMakeInput{ItemID: 181003})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	// Restart after an entire missed week. A fixed world recovers offline owners;
	// the event must remain in its original room despite the current period.
	now = now.Add(7 * 24 * time.Hour)
	reopened := open()
	defer reopened.Close()
	c := &message.Context{Store: reopened, Engine: e, Initialize: init}
	if err = advanceRocketTimer(context.Background(), c, world); err != nil {
		t.Fatal(err)
	}
	if err = advanceRocketTimer(context.Background(), c, world); err != nil {
		t.Fatal(err)
	}
	r, err := reopened.LoadOrCreate(account, inits[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 181002)) != 1 || gameplay.Get(r, gameplay.Key(13005, 182001)) != 0 {
		t.Fatal("recovery must be automatic, ship remains claimable")
	}
	room, err := reopened.LoadOrCreate(scope, inits[scope])
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := gameplay.ChatRead(room, 0)
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	newScope, err := e.RocketNoticeScope(r)
	if err != nil || newScope == scope {
		t.Fatal(newScope, err)
	}
	inits[newScope] = func() *storage.Role { return gameplay.ChatInitial(newScope) }
	_, err = reopened.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		out, er := e.RocketMakeWithNotice(rs[world], rs[account], rs[newScope], "settle", gameplay.RocketMakeInput{})
		if er != nil {
			return er
		}
		if len(out.(map[string]any)["list"].([]any)) != 1 {
			t.Fatal("old flight lost")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	room, err = reopened.LoadOrCreate(newScope, inits[newScope])
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err = gameplay.ChatRead(room, 0)
	if err != nil || len(rows) != 0 {
		t.Fatal("old announcement leaked to new period", rows, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = advanceRocketTimer(ctx, c, world); err != context.Canceled {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { RunActivityTimers(ctx, c, func(er error) { t.Error(er) }); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timer did not stop")
	}
}
