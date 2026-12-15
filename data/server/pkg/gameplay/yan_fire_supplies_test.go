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

func TestYanFireSuppliesRealGiftProductionAndEscrow(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-supplies-%d", time.Now().UnixNano())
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

	gift := func(store *storage.Store, op string, item, count int64) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireGiftCommand(roles[world], roles[account], op, 813, item, count, "0")
			return err
		})
		return out, err
	}
	if _, err = gift(a, "getBoxReward", 0, 0); !IsRefusal(err) {
		t.Fatal("level reward before contributions")
	}
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		if _, err := e.YanFireGiftCommand(roles[world], roles[account], "sendPlot", 813, 161006, 1, ""); err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal("gift rollback", err)
	}
	race := func(op string, item, count int64) {
		t.Helper()
		ch := make(chan error, 12)
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				store := a
				if i%2 == 1 {
					store = b
				}
				_, err := gift(store, op, item, count)
				ch <- err
			}(i)
		}
		wg.Wait()
		close(ch)
		wins := 0
		for err := range ch {
			if err == nil {
				wins++
			} else if !IsRefusal(err) {
				t.Fatal(err)
			}
		}
		if wins != 1 {
			t.Fatalf("%s successful transactions=%d", op, wins)
		}
	}
	race("sendPlot", 161006, 1)
	info, err := gift(a, "plotInfo", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	view := info.(map[string]any)
	if view["lv"] != int64(2) || view["canReceive"] != int64(10) || len(view["noticeInfo"].([]any)) != 1 {
		t.Fatalf("wrong contribution projection %v", view)
	}
	flags, err := command(a, "getRedPoint", nil)
	if err != nil || flags.(map[string]any)["plotReward"] != true {
		t.Fatal("camp level producer missing red point", err)
	}
	race("getSendPlotReward", 0, 0)
	race("getBoxReward", 0, 0)
	supply := func(store *storage.Store, op string, count int64, enabled bool) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(r map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireSuppliesCommand(r[world], r[account], op, 813, count, enabled)
			return err
		})
		return out, err
	}
	if _, err = supply(a, "autoUseItem", 10, true); err != nil {
		t.Fatal(err)
	}
	_, err = a.TransactionMany(initial, func(r map[string]*storage.Role) error {
		if _, err := e.YanFireSuppliesCommand(r[world], r[account], "backAutoUseItem", 813, 0, false); err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	period, _, _ := e.activityPeriod()
	now = time.Unix(period+7*86400+34*3600+1, 0)
	battle("enter", YanFireBattleArgs{})
	r, err := a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 63195) != 10 || Get(r, 62195) != 0 {
		t.Fatal("period reset destroyed deposit or retained auto flag")
	}
	if _, err = supply(a, "autoUseItem", 0, true); err != nil {
		t.Fatal(err)
	}
	battle("summon", YanFireBattleArgs{Summons: map[int64]int64{1: 500}})
	record, err := supply(a, "getUseItemRecord", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	records := record.(map[string]any)["recordList"].([]map[string]any)
	if len(records) != 1 {
		t.Fatal("missing actual consumption record", record)
	}
	cost, _ := activityNumber(records[0]["costCount"])
	if cost != 4 {
		t.Fatal("wrong actual escrow cost", record)
	}
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := supply(s, "backAutoUseItem", 0, false)
			ch <- err
		}(i)
	}
	wg.Wait()
	close(ch)
	success := 0
	for err := range ch {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("escrow returned repeatedly", success)
	}
	if _, err = supply(reopened, "backAutoUseItem", 0, false); !IsRefusal(err) {
		t.Fatal("reopen duplicate refund")
	}
	if _, err = supply(a, "useCavalryItem", 1, false); err != nil {
		t.Fatal(err)
	}
	r, err = a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 161002)) != 5 || Get(r, Key(2005, 161002)) != 10 || Get(r, 63195) != 0 {
		t.Fatal("escrow conservation/lifetime duplication", Get(r, Key(13005, 161002)), Get(r, Key(2005, 161002)), Get(r, 63195))
	}
}
