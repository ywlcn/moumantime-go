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

func TestYanFireLevelFromActualConquests(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 20, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, err = storage.OpenConfig(c)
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
	prefix := fmt.Sprintf("yan-level-%d", time.Now().UnixNano())
	world := prefix + "world"
	accounts := map[int64]string{101: prefix + "leader", 202: prefix + "member", 303: prefix + "enemy"}
	initial := map[string]func() *storage.Role{}
	giant := int64(0)
	for _, r := range cfg.Tables["Giant"] {
		if r.N("soldier_type") == 1 && (giant == 0 || r.N("tid") < giant) {
			giant = r.N("tid")
		}
	}
	for id, account := range accounts {
		id, account := id, account
		initial[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 5038), 1)
			r.Set(Key(1022, giant), 1)
			r.Set(Key(52099, giant), 100000000)
			return r
		}
	}
	initial[world] = func() *storage.Role {
		r := &storage.Role{ID: 9000, Account: world, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Leader: 101, Name: "A", Members: map[int64]UnionMember{101: {ID: 101, Account: accounts[101], Job: 1}, 202: {ID: 202, Account: accounts[202], Job: 4}}}, 303: {ID: 303, Leader: 303, Name: "B", Members: map[int64]UnionMember{303: {ID: 303, Account: accounts[303], Job: 1}}}}})
		return r
	}
	battle := func(op string, args YanFireBattleArgs) {
		t.Helper()
		args.ActivityID = 813
		_, err := a.TransactionMany(initial, func(r map[string]*storage.Role) error {
			_, err := e.YanFireBattleCommand(r[world], r[accounts[101]], op, args)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	battle("enter", YanFireBattleArgs{})
	level := func(store *storage.Store) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(r map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireLevelUp(r[world], r[accounts[101]], 813)
			return err
		})
		return out, err
	}
	if _, err := level(a); !IsRefusal(err) {
		t.Fatal("login minted officer level")
	}
	snapshot := func() *YanFireBattle {
		t.Helper()
		r, err := a.LoadOrCreate(world, initial[world])
		if err != nil {
			t.Fatal(err)
		}
		v, err := readPrivate[*YanFireBattle](r, yanFireBattleKey)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	pathTo := func(from, to int64) []int64 {
		queue := [][]int64{{from}}
		seen := map[int64]bool{from: true}
		for len(queue) > 0 {
			path := queue[0]
			queue = queue[1:]
			last := path[len(path)-1]
			if last == to {
				return path
			}
			for _, raw := range cfg.Get("YanFireCity", last).A("connect_city") {
				id, ok := activityNumber(raw)
				if !ok || seen[id] || cfg.Get("YanFireCity", id).N("type") == 1 && id != 1075 {
					continue
				}
				seen[id] = true
				queue = append(queue, append(append([]int64{}, path...), id))
			}
		}
		return nil
	}
	for _, row := range cfg.Tables["YanFireCity"] {
		if row.N("type") != 2 || row.N("init_camp") != 4 {
			continue
		}
		b := snapshot()
		if yanFireCombat(b).Scores[101] >= 10000000 {
			break
		}
		team := b.Players[accounts[101]].Teams[1]
		if team.Count < 1000 {
			battle("summon", YanFireBattleArgs{Summons: map[int64]int64{1: 1000 - team.Count}})
		}
		path := pathTo(team.CurTile, row.N("tid"))
		if len(path) < 2 {
			continue
		}
		battle("move", YanFireBattleArgs{SoldierType: 1, Path: path})
		now = now.Add(time.Duration(len(path)+601) * time.Second)
		battle("ping", YanFireBattleArgs{})
	}
	bstate := snapshot()
	if yanFireCombat(bstate).Scores[101] < 10000000 || yanFireCombat(bstate).Scores[101] >= 30000000 {
		t.Fatal("conquest qualification not established", yanFireCombat(bstate).Scores[101])
	}
	rollback := errors.New("rollback officer")
	_, err = a.TransactionMany(initial, func(r map[string]*storage.Role) error {
		if _, err := e.YanFireLevelUp(r[world], r[accounts[101]], 813); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := level(s)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				success++
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if success != 1 {
		t.Fatal("concurrent officer levels", success)
	}
	bstate = snapshot()
	player := bstate.Players[accounts[101]]
	if player.Level != 2 || player.Teams[1].Level != 2 {
		t.Fatal("officer not projected into team")
	}
	if e.yanFireRecruitRate(player) != 120 || e.yanFireMoveDuration(player, 10) != 10000 {
		t.Fatal("original grade buffs not effective")
	}
	reopened := open()
	defer reopened.Close()
	if _, err = level(reopened); !IsRefusal(err) {
		t.Fatal("reopen upgraded without higher merit")
	}
	battle("ping", YanFireBattleArgs{})
	r, err := a.LoadOrCreate(accounts[101], initial[accounts[101]])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 6195) != 2 {
		t.Fatal("ping reset officer level")
	}
}
