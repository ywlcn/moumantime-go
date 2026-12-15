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

func TestYanFireFifthRankPromotionAndDemotion(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-fifth-%d", time.Now().UnixNano())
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
	// Boundary fixture: rank/merit values are deliberately seeded here. The
	// independent officer and jungle tests exercise real merit production.
	_, err = a.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		roster, err := e.yanFireWorld(rs[world])
		if err != nil {
			return err
		}
		battle, err := e.yanFireBattle(rs[world], roster.Period)
		if err != nil {
			return err
		}
		p := battle.Players[account]
		p.Level = 4
		c := yanFireCombat(battle)
		c.Scores[p.ID] = 90000000
		for i := int64(0); i < 30; i++ {
			id := 1000 + i
			battle.Players[fmt.Sprint(id)] = &YanFirePlayer{ID: id, Camp: p.Camp, Level: 1, Max: map[int64]int64{}, Teams: map[int64]*YanFireTeam{}}
			c.Scores[id] = 90000001
			if i == 29 {
				c.Scores[id] = 1
			}
		}
		return writePrivate(rs[world], yanFireBattleKey, battle)
	})
	if err != nil {
		t.Fatal(err)
	}
	upgrade := func(s *storage.Store, fail error) error {
		_, err := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			_, err := e.YanFireLevelUp(rs[world], rs[account], 813)
			if err != nil {
				return err
			}
			return fail
		})
		return err
	}
	fail := errors.New("fifth rollback")
	if err = upgrade(a, fail); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			results <- upgrade(s, nil)
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatal("fifth duplicate upgrade", wins)
	}
	r, err := a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 6195) != 5 || Get(r, 47195) != 30 || Get(r, Key(73195, 4)) != 500 {
		t.Fatal("fifth grade, true rank, or buff not projected")
	}
	if e.yanFireMoveDuration(&YanFirePlayer{Level: 5}, 10) != 5000 {
		t.Fatal("original integer speed mismatch")
	}
	_, err = a.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		roster, err := e.yanFireWorld(rs[world])
		if err != nil {
			return err
		}
		battle, err := e.yanFireBattle(rs[world], roster.Period)
		if err != nil {
			return err
		}
		yanFireCombat(battle).Scores[1029] = 90000002
		return writePrivate(rs[world], yanFireBattleKey, battle)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "ping", YanFireBattleArgs{}); err != nil {
		t.Fatal(err)
	}
	r, err = a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 6195) != 4 || Get(r, 47195) != 31 || Get(r, Key(73195, 4)) != 400 {
		t.Fatal("lost top30 eligibility did not demote")
	}
	if err = upgrade(a, nil); !IsRefusal(err) {
		t.Fatal("rank31 upgraded", err)
	}
	a.Close()
	a = open()
	defer a.Close()
	if err = upgrade(a, nil); !IsRefusal(err) {
		t.Fatal("reopen rank bypass", err)
	}
}
