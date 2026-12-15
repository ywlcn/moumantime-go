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

func TestYanFireGovernanceActualCampAuthorization(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-governance-%d", time.Now().UnixNano())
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

	peer := prefix + "-peer"
	initial[peer] = func() *storage.Role { r := initial[account](); r.ID = 202; r.Account = peer; return r }
	originalWorld := initial[world]
	initial[world] = func() *storage.Role {
		r := originalWorld()
		u, _ := ReadUnions(r)
		u.Guilds[101].Members[202] = UnionMember{ID: 202, Account: peer, Job: 4}
		_ = writePrivate(r, "unions", u)
		return r
	}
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

	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		_, err := e.YanFireBattleCommand(roles[world], roles[peer], "enter", YanFireBattleArgs{ActivityID: 813})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	gov := func(store *storage.Store, who, op string, camp, player, tile int64, list []int64, text string) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireGovernanceCommand(roles[world], roles[who], op, 813, camp, player, tile, list, text)
			return err
		})
		return out, err
	}
	members, err := gov(a, account, "getAllCampPlayerInfo", 1, 0, 0, nil, "")
	if err != nil || len(members.(map[string]any)["roleList"].([]any)) != 2 {
		t.Fatal("actual camp roster", err)
	}
	unions, err := gov(a, account, "getCampUnionList", 1, 0, 0, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if unions.(map[string]any)["unionList"].([]any)[0].(map[string]any)["value"].(int64) <= 0 {
		t.Fatal("union score has no battle producer")
	}
	if _, err = gov(a, peer, "setCommander", 0, 0, 0, []int64{101, 202}, ""); !IsRefusal(err) {
		t.Fatal("nonleader appointed commander")
	}
	if _, err = gov(a, account, "setCommander", 0, 0, 0, []int64{101, 999}, ""); !IsRefusal(err) {
		t.Fatal("foreign commander admitted")
	}
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		if _, err := e.YanFireGovernanceCommand(roles[world], roles[account], "setCommander", 813, 0, 0, 0, []int64{101, 202}, ""); err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if _, err = gov(a, peer, "signTile", 0, 0, 1069, nil, "rally"); !IsRefusal(err) {
		t.Fatal("rolled-back commander marked city")
	}
	if _, err = gov(a, account, "setCommander", 0, 0, 0, []int64{101, 202}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = gov(a, peer, "signTile", 0, 0, 1069, nil, "rally"); err != nil {
		t.Fatal(err)
	}
	var notice *YanFireMarkNotice
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		var err error
		notice, err = NewYanFireMarkNotice(roles[world], world, 101)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = gov(a, account, "signTile", 0, 0, 1069, nil, ""); err != nil {
		t.Fatal(err)
	}
	roles, err := a.TransactionMany(initial, func(map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	_, data, err := notice.Refresh(roles[world])
	if err != nil || len(data.(map[string]any)) != 0 {
		t.Fatal("old queued mark revived removed command")
	}
	ch2 := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			_, err := gov(store, account, "setCityMaster", 0, 202, 1069, nil, "")
			ch2 <- err
		}(i)
	}
	wg.Wait()
	close(ch2)
	success := 0
	for err := range ch2 {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("city appointment committed %d times", success)
	}
	roles, err = reopened.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		return e.YanFireGovernanceProject(roles[world], roles[peer])
	})
	if err != nil {
		t.Fatal(err)
	}
	if Get(roles[peer], 17195) != 101 || Get(roles[peer], Key(18195, 202)) != 1 || Get(roles[peer], Key(41195, 1069)) != 202 {
		t.Fatal("governance did not persist across reopen")
	}
	if path := os.Getenv("YAN_FIRE_GOVERNANCE_FIXTURE"); path != "" {
		data, _ := json.Marshal(map[string]any{"members": members, "unions": unions})
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestYanFireGovernanceCaptureClearsEnemyCityMaster(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	period := int64(1792368000)
	start := period + 34*3600
	b := &YanFireBattle{Period: period, Tiles: map[int64]*YanFireTile{1070: {ID: 1070, Camp: 4, NPCCount: 50, NPCPower: 4000, Master: 999}}, Players: map[string]*YanFirePlayer{"a": {ID: 101, Camp: 1, Entered: start, Teams: map[int64]*YanFireTeam{1: {PlayerID: 101, TeamID: 1011, Camp: 1, SoldierType: 1, Count: 1000, Power: 100000000, CurTile: 1070, FinalTile: 1070, ArriveMS: start * 1000}}}}}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(start+60, 0) }}
	e.yanFireCombatTick(b)
	if b.Tiles[1070].Camp != 1 || b.Tiles[1070].Master != 0 {
		t.Fatal("enemy city master survived capture")
	}
}
