package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestYanFireBootstrapBattleFund(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-bootstrap-%d", time.Now().UnixNano())
	world, account := prefix+"-world", prefix+"-actor"
	giant := int64(0)
	for _, row := range cfg.Tables["Giant"] {
		if row.N("soldier_type") == 1 && (giant == 0 || row.N("tid") < giant) {
			giant = row.N("tid")
		}
	}
	initial := map[string]func() *storage.Role{account: func() *storage.Role {
		r := &storage.Role{ID: 101, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5038), 1)
		r.Set(Key(1022, giant), 1)
		r.Set(Key(52099, giant), 100000000)
		r.Set(Key(13005, 161001), 1)
		return r
	}, world: func() *storage.Role {
		r := &storage.Role{ID: 102, Account: world, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Leader: 101, Members: map[int64]UnionMember{101: {ID: 101, Account: account, Job: 1}}}}})
		return r
	}}
	battle := func(op string, args YanFireBattleArgs) any {
		t.Helper()
		args.ActivityID = 813
		var out any
		_, err := a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireBattleCommand(roles[world], roles[account], op, args)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	command := func(store *storage.Store, op string, tiles []int64) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireEconomyCommand(roles[world], roles[account], op, 813, tiles)
			return err
		})
		return out, err
	}
	battle("enter", YanFireBattleArgs{})
	battle("summon", YanFireBattleArgs{Summons: map[int64]int64{1: 1000}})
	battle("move", YanFireBattleArgs{SoldierType: 1, Path: []int64{1075, 1074, 1070}})
	now = now.Add(62 * time.Second)
	first, err := command(a, "reputationInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	find := func(v any, tile int64) map[string]any {
		for _, x := range v.(map[string]any)["cityList"].([]any) {
			row := x.(map[string]any)
			if row["tileTid"].(int64) == tile {
				return row
			}
		}
		return nil
	}
	if row := find(first, 1070); row == nil || row["num"].(int64) != 0 {
		t.Fatalf("captured city earned before capture: %v", row)
	}
	now = now.Add(30 * time.Second)
	half, err := command(a, "reputationInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if find(half, 1070)["num"].(int64) != 5 {
		t.Fatal("partial minute discarded")
	}
	fail := errors.New("forced city economy rollback")
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		if _, err := e.YanFireEconomyCommand(roles[world], roles[account], "receiveReputationReward", 813, nil); err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			_, err := command(store, "receiveReputationReward", nil)
			results <- err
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
		t.Fatalf("city payout successes=%d", wins)
	}
	reopened := open()
	defer reopened.Close()
	if _, err = command(reopened, "receiveReputationReward", nil); !IsRefusal(err) {
		t.Fatal("reopen duplicated city yield", err)
	}
	if _, err = command(a, "getTaskStrategicReward", []int64{1069}); !IsRefusal(err) {
		t.Fatal("unoccupied task paid")
	}
	battle("move", YanFireBattleArgs{SoldierType: 1, Path: []int64{1070, 1069}})
	now = now.Add(181 * time.Second)
	red, err := command(a, "getRedPoint", nil)
	if err != nil {
		t.Fatal(err)
	}
	if red.(map[string]any)["cityReward"] != true {
		t.Fatal("real occupation did not produce daily task")
	}
	task, err := command(a, "getTaskStrategicReward", []int64{1069})
	if err != nil {
		t.Fatal(err)
	}
	if len(task.(*Award).IDs) != 1 || task.(*Award).Counts[0] != 1 {
		t.Fatal("wrong task award")
	}
	if _, err = command(a, "getTaskStrategicReward", []int64{1069}); !IsRefusal(err) {
		t.Fatal("daily task duplicate")
	}
	fund := func(store *storage.Store, op string, args map[string]any, rollback bool) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var er error
			out, er = e.GenericActivityCommand(roles[account], 813, op, args)
			if er != nil {
				return er
			}
			if rollback {
				return fail
			}
			return nil
		})
		return out, err
	}
	buy := map[string]any{"mallId": int64(1), "count": int64(1)}
	if _, err = fund(a, "buyMall", map[string]any{"mallId": int64(2), "count": int64(1)}, false); !IsRefusal(err) {
		t.Fatal("unearned copper purchased tier2", err)
	}
	if _, err = fund(a, "buyMall", buy, true); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	results = make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			_, err := fund(store, "buyMall", buy, false)
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	wins = 0
	for err := range results {
		if err == nil {
			wins++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("fund purchase wins=%d", wins)
	}
	if _, err = fund(reopened, "buyMall", buy, false); !IsRefusal(err) {
		t.Fatal("reopen repurchase", err)
	}
	claim := map[string]any{"idList": []any{int64(1)}}
	if _, err = fund(a, "getBattlePassRewards", claim, true); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	paid, err := fund(a, "getBattlePassRewards", claim, false)
	if err != nil {
		t.Fatal("real NPC defeat did not produce condition", err)
	}
	award := paid.(*Award)
	var total int64
	for _, n := range award.Counts {
		total += n
	}
	if total != 2 {
		t.Fatalf("normal+paid actual reward %v", award)
	}
	if _, err = fund(reopened, "getBattlePassRewards", claim, false); !IsRefusal(err) {
		t.Fatal("reopen duplicate claim", err)
	}
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		r := roles[account]
		p, err := e.activityProgress(r, 813)
		if err != nil {
			return err
		}
		if p.Progress[1] <= 0 || !p.Tiers[1] || p.Tiers[2] || Get(r, Key(13005, 161006)) != 0 {
			t.Fatalf("bad earned progress/tiers/copper: %+v", p)
		}
		detail, err := e.ActivityDetail(r, 813)
		if err != nil {
			return err
		}
		if out := os.Getenv("YAN_FIRE_BOOTSTRAP_JSON"); out != "" {
			data, _ := json.Marshal(map[string]any{"detail": detail, "main": e.ActivityMain(r), "attributes": r.Attributes})
			if err = os.WriteFile(out, data, 0600); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = fund(a, "getBattlePassRewards", claim, false); !IsRefusal(err) {
		t.Fatal("old week kills reused", err)
	}
}
