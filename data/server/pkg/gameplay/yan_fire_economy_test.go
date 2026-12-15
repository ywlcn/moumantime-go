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

func TestYanFireEconomyProductionConcurrentRollbackReopen(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-economy-%d", time.Now().UnixNano())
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
	if path := os.Getenv("YAN_FIRE_ECONOMY_FIXTURE"); path != "" {
		data, _ := json.Marshal(map[string]any{"first": first, "half": half, "red": red, "task": task})
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestYanFireEconomyOfflineIncomeMatchesChronologicalCapture(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	period := int64(1792368000)
	start := period + 34*3600
	fresh := func() *YanFireBattle {
		return &YanFireBattle{Period: period, Tiles: map[int64]*YanFireTile{1070: {ID: 1070, Camp: 4, NPCCount: 50, NPCPower: 4000}}, Players: map[string]*YanFirePlayer{
			"early": {ID: 101, Camp: 1, Entered: start, Teams: map[int64]*YanFireTeam{1: {PlayerID: 101, TeamID: 1011, Camp: 1, SoldierType: 1, Count: 1000, Power: 100000000, CurTile: 1070, FinalTile: 1070, ArriveMS: start * 1000}}},
			"late":  {ID: 102, Camp: 1, Entered: start, Teams: map[int64]*YanFireTeam{1: {PlayerID: 102, TeamID: 1021, Camp: 1, SoldierType: 1, Count: 1000, Power: 100000000, CurTile: 1074, FinalTile: 1070, ArriveMS: (start + 90) * 1000, EndMS: (start + 90) * 1000}}},
		}}
	}
	now := start
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	online, offline := fresh(), fresh()
	for _, elapsed := range []int64{0, 30, 60, 90, 120, 150, 180} {
		now = start + elapsed
		e.yanFireSettle(online)
		e.yanFireCombatTick(online)
		if elapsed == 60 && len(online.Combat.Fights[1070].Report.Attack) != 1 {
			t.Fatal("late army fought before arrival")
		}
	}
	e.yanFireSettle(offline)
	e.yanFireCombatTick(offline)
	a, _ := json.Marshal(online)
	b, _ := json.Marshal(offline)
	if string(a) != string(b) {
		t.Fatalf("offline differs from continuous polls\nonline=%s\noffline=%s", a, b)
	}
	e.yanFireCombatTick(offline)
	again, _ := json.Marshal(offline)
	if string(b) != string(again) {
		t.Fatal("same-clock poll changed casualties/healing")
	}
	if offline.Combat.Recovered[101] == 0 {
		t.Fatal("test did not exercise elapsed injury recovery")
	}
	if offline.Economy.Players[101].Cities[1070].Fame != 1200 {
		t.Fatal("city income did not begin at capture clock")
	}
}

func TestYanFireEconomyMigrationNoRetroactiveYield(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	start := int64(1792368000) + 34*3600
	b := &YanFireBattle{Period: start - 34*3600, Combat: &YanFireCombat{Through: start + 3600}, Tiles: map[int64]*YanFireTile{1070: {ID: 1070, Camp: 1}}, Players: map[string]*YanFirePlayer{"p": {ID: 1, Camp: 1, Entered: start}}}
	e := &Engine{Config: cfg}
	e.yanFireEconomyTick(b, start+3600)
	if b.Economy.Players[1].Cities[1070].Fame != 0 {
		t.Fatal("new economy retroactively minted income")
	}
	e.yanFireEconomyTick(b, start+3660)
	if b.Economy.Players[1].Cities[1070].Fame != 600 {
		t.Fatal("new economy did not accrue actual elapsed minute")
	}
	b.Tiles[1070].Camp = 2
	e.yanFireEconomyTick(b, start+3720)
	if b.Economy.Players[1].Cities[1070].Fame != 600 {
		t.Fatal("lost city still produced income")
	}
}
