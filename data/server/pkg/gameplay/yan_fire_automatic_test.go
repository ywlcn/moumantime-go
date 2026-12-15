package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestYanFireAutomaticConservesAndRestarts(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC) // first battle second, UTC+8 34h.
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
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
	prefix := fmt.Sprintf("yan-auto-%d", time.Now().UnixNano())
	world, account := prefix+"-world", prefix+"-actor"
	giant := int64(0)
	for _, row := range cfg.Tables["Giant"] {
		if row.N("soldier_type") == 1 && (giant == 0 || row.N("tid") < giant) {
			giant = row.N("tid")
		}
	}
	if giant == 0 {
		t.Fatal("no actual giant")
	}
	initial := map[string]func() *storage.Role{account: func() *storage.Role {
		r := &storage.Role{ID: 101, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5038), 1)
		r.Set(Key(1022, giant), 1)
		r.Set(Key(52099, giant), 1)
		return r
	}, world: func() *storage.Role {
		r := &storage.Role{ID: 102, Account: world, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Leader: 101, Members: map[int64]UnionMember{101: {ID: 101, Account: account, Job: 1}}}}})
		return r
	}}
	call := func(s *storage.Store, op string, args YanFireBattleArgs) (any, error) {
		args.ActivityID = YanFireActivityID
		var out any
		_, err := s.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireBattleCommand(roles[world], roles[account], op, args)
			return err
		})
		return out, err
	}
	if _, err = call(a, "enter", YanFireBattleArgs{}); err != nil {
		t.Fatal(err)
	}
	auto := func(s *storage.Store, op string, target int64, on bool) error {
		_, err := s.TransactionMany(initial, func(r map[string]*storage.Role) error {
			_, err := e.YanFireAutomaticCommand(r[world], r[account], op, 813, 1, target, on)
			return err
		})
		return err
	}
	read := func() (*YanFireBattle, *YanFirePlayer) {
		t.Helper()
		r, err := a.LoadOrCreate(world, initial[world])
		if err != nil {
			t.Fatal(err)
		}
		w, err := e.yanFireWorld(r)
		if err != nil {
			t.Fatal(err)
		}
		v, err := e.yanFireBattle(r, w.Period)
		if err != nil {
			t.Fatal(err)
		}
		return v, v.Players[account]
	}
	battle, p := read()
	target := int64(0)
	for _, row := range cfg.Tables["YanFireCity"] {
		id := row.N("tid")
		if row.N("type") == 2 && battle.Tiles[id].Camp != p.Camp {
			if _, err = e.yanFireAutoPath(battle, p, id); err == nil {
				target = id
				break
			}
		}
	}
	if target == 0 {
		t.Fatal("no reachable real enemy city")
	}
	if err = auto(a, "setStrategicObj", 9999999, false); !IsRefusal(err) {
		t.Fatal("invalid target accepted", err)
	}
	if err = auto(a, "setStrategicObj", target, false); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("rollback automation")
	_, err = a.TransactionMany(initial, func(r map[string]*storage.Role) error {
		_, err := e.YanFireAutomaticCommand(r[world], r[account], "setAutoMove", 813, 1, 0, true)
		if err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	_, p = read()
	if yanFireAutomatic(p).Move[1] || p.Teams[1].EndMS != 0 {
		t.Fatal("rollback leaked")
	}
	// All concurrent polls share actual one-second reserves, one team and one march.
	now = now.Add(time.Second)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- auto(s, "setAutoMove", 0, true)
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	battle, p = read()
	team := p.Teams[1]
	if team.Count != 100 || p.Reserve != 0 || team.EndMS <= e.Sec()*1000 || team.FinalTile != target {
		t.Fatalf("auto did not use actual reserves once: %+v / %d", team, p.Reserve)
	}
	if !yanFireAutomatic(p).Summon[1] {
		t.Fatal("auto march did not enable recruit")
	}
	firstEnd := team.EndMS
	if err = auto(a, "setAutoSummon", 0, false); err != nil {
		t.Fatal(err)
	}
	_, p = read()
	if yanFireAutomatic(p).Move[1] || yanFireAutomatic(p).Summon[1] || p.Teams[1].EndMS != firstEnd {
		t.Fatal("disable changed running march or flags")
	}
	// Actual weak army loses to configured NPCs; disabled automation cannot replace losses.
	now = time.UnixMilli(firstEnd + 120000)
	if _, err = call(a, "ping", YanFireBattleArgs{}); err != nil {
		t.Fatal(err)
	}
	_, p = read()
	if p.Teams[1].Count != 0 || p.Teams[1].EndMS != 0 || p.Teams[1].CurTile != cfg.Get("YanFireCamp", p.Camp).N("born_city") {
		t.Fatalf("actual defeated team not home: %+v", p.Teams[1])
	}
	reserve := p.Reserve
	if err = auto(a, "setAutoMove", 0, true); err != nil {
		t.Fatal(err)
	}
	_, p = read()
	if p.Teams[1].Count != p.Max[1] || p.Reserve != reserve-p.Max[1] || p.Teams[1].EndMS <= e.Sec()*1000 {
		t.Fatal("actual resupply/remarch absent")
	}
	a.Close()
	a = open()
	defer a.Close()
	_, p = read()
	if !yanFireAutomatic(p).Move[1] || yanFireAutomatic(p).Goals[1] != target {
		t.Fatal("reopen lost automation")
	}
}
