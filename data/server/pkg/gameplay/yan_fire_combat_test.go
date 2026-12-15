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

func TestYanFireCombatClockCasualtyCaptureAndRecovery(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-combat-%d", time.Now().UnixNano())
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
	command := func(store *storage.Store, op string, tile, use int64) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireCombatCommand(roles[world], roles[account], op, 813, tile, use)
			return err
		})
		return out, err
	}
	battle("enter", YanFireBattleArgs{})
	battle("summon", YanFireBattleArgs{Summons: map[int64]int64{1: 1000}})
	battle("move", YanFireBattleArgs{SoldierType: 1, Path: []int64{1075, 1074, 1070}})
	now = now.Add(2 * time.Second)
	first, err := command(a, "fight", 1070, 0)
	if err != nil {
		t.Fatal(err)
	}
	if first.(*YanFireFightReport).Round != 0 || first.(*YanFireFightReport).Defend[0].Loss.Before != 200000 {
		t.Fatalf("bad initial battle: %+v", first)
	}
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		_, err := e.YanFireBattleCommand(roles[world], roles[account], "move", YanFireBattleArgs{ActivityID: 813, SoldierType: 1, Path: []int64{1070, 1074}})
		return err
	})
	if !IsRefusal(err) {
		t.Fatalf("fighting team escaped: %v", err)
	}
	fail := errors.New("forced acceleration rollback")
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		_, err := e.YanFireCombatCommand(roles[world], roles[account], "fightSpeedUp", 813, 1070, 1)
		if err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if _, err = command(a, "fightSpeedUp", 1070, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = command(a, "fightSpeedUp", 1070, 1); !IsRefusal(err) {
		t.Fatalf("spent unavailable drum: %v", err)
	}
	now = now.Add(9 * time.Second)
	report, err := command(a, "fight", 1070, 0)
	if err != nil || report.(*YanFireFightReport).Round != 0 {
		t.Fatalf("early round: %v %v", report, err)
	}
	now = now.Add(time.Second)
	var wg sync.WaitGroup
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			out, err := command(store, "fight", 1070, 0)
			if err == nil && out.(*YanFireFightReport).Round != 1 {
				err = errors.New("duplicate/incorrect round")
			}
			ch <- err
		}(i)
	}
	wg.Wait()
	close(ch)
	for err := range ch {
		if err != nil {
			t.Fatal(err)
		}
	}
	report, err = command(a, "fight", 1070, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := report.(*YanFireFightReport)
	if r.Attack[0].Loss.Lost != 2 || r.Defend[0].Loss.Lost != 200000 {
		t.Fatalf("loss mismatch: %+v", r)
	}
	self, err := command(a, "getSelfReport", 0, 0)
	if err != nil || len(self.(map[string]any)["reportList"].([]map[string]any)) != 1 {
		t.Fatalf("duplicate report: %v %v", self, err)
	}
	city, err := command(a, "getCityReport", 0, 0)
	if err != nil || len(city.(map[string]any)["cityReportList"].([]map[string]any)) != 1 {
		t.Fatal("capture report missing", err)
	}
	detail, err := command(a, "getTileDetail", 1070, 0)
	if err != nil || len(detail.(map[string]any)["npcList"].([]any)) != 0 {
		t.Fatal("dead garrison survived", err)
	}
	roles, err := a.TransactionMany(initial, func(roles map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	w, err := e.yanFireBattle(roles[world], func() int64 { s, _, _ := e.activityPeriod(); return s }())
	if err != nil {
		t.Fatal(err)
	}
	if w.Tiles[1070].Camp != 1 || w.Players[account].Teams[1].Count != 998 || Get(roles[account], 25195) != 200000 || Get(roles[account], Key(13005, 161001)) != 0 {
		t.Fatal("capture/casualty/score/cost not durable")
	}
	if _, err = command(a, "woundedSummon", 0, 0); !IsRefusal(err) {
		t.Fatal("unrecovered wounded recruited")
	}
	now = now.Add(time.Second)
	c := open()
	defer c.Close()
	recovered, err := command(c, "woundedSummon", 0, 0)
	if err != nil || recovered.(map[string]any)["count"] != int64(1) {
		t.Fatalf("recovery: %v %v", recovered, err)
	}
	if _, err = command(c, "woundedSummon", 0, 0); !IsRefusal(err) {
		t.Fatal("duplicate recovered recruitment")
	}
	if path := os.Getenv("YAN_FIRE_COMBAT_FIXTURE"); path != "" {
		data, err := json.Marshal(map[string]any{"first": first, "fight": report, "self": self, "city": city, "detail": detail, "recovered": recovered})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestYanFireCombatOfflineMatchesChronologicalArrival(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	period := int64(1792368000)
	start := period + 34*3600
	fresh := func() *YanFireBattle {
		return &YanFireBattle{Period: period, Tiles: map[int64]*YanFireTile{1070: {ID: 1070, Camp: 4, NPCCount: 2000, NPCPower: 100}}, Players: map[string]*YanFirePlayer{
			"early": {ID: 101, Camp: 1, Teams: map[int64]*YanFireTeam{1: {PlayerID: 101, TeamID: 1011, Camp: 1, SoldierType: 1, Count: 1000, Power: 10000, CurTile: 1070, FinalTile: 1070, ArriveMS: start * 1000}}},
			"late":  {ID: 102, Camp: 1, Teams: map[int64]*YanFireTeam{1: {PlayerID: 102, TeamID: 1021, Camp: 1, SoldierType: 1, Count: 1000, Power: 10000, CurTile: 1074, FinalTile: 1070, ArriveMS: (start + 90) * 1000, EndMS: (start + 90) * 1000}}},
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
}
