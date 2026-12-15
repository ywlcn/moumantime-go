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

func TestYanFireBattleRecruitMoveRollbackReopen(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-battle-%d", time.Now().UnixNano())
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
		r.Set(Key(52099, giant), 10000)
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
	if _, err = call(a, "ping", YanFireBattleArgs{}); !IsRefusal(err) {
		t.Fatalf("ping before enter: %v", err)
	}
	enter, err := call(a, "enter", YanFireBattleArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if len(enter.(map[string]any)["tileInfoList"].([]any)) != len(cfg.Tables["YanFireCity"]) {
		t.Fatal("incomplete map")
	}
	teams := enter.(map[string]any)["myTeamList"].([]*YanFireTeam)
	if len(teams) != 1 || teams[0].Giant != giant || teams[0].Count != 0 {
		t.Fatalf("invented team: %+v", teams)
	}
	if _, err = call(a, "summon", YanFireBattleArgs{Summons: map[int64]int64{1: 1}}); !IsRefusal(err) {
		t.Fatalf("unearned initial reserves: %v", err)
	}
	now = now.Add(time.Second)
	var wg sync.WaitGroup
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := call(s, "summon", YanFireBattleArgs{Summons: map[int64]int64{1: 75}})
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
		t.Fatalf("recruit commits=%d", wins)
	}
	fail := errors.New("forced after movement failure")
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		_, err := e.YanFireBattleCommand(roles[world], roles[account], "move", YanFireBattleArgs{ActivityID: 813, SoldierType: 1, Path: []int64{1075, 1074}})
		if err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if _, err = call(a, "move", YanFireBattleArgs{SoldierType: 1, Path: []int64{1075, 1001}}); !IsRefusal(err) {
		t.Fatalf("teleport accepted: %v", err)
	}
	moved, err := call(a, "move", YanFireBattleArgs{SoldierType: 1, Path: []int64{1075, 1074}, HomePath: []int64{1075, 1074}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "summon", YanFireBattleArgs{Summons: map[int64]int64{1: 1}}); !IsRefusal(err) {
		t.Fatalf("recruit marching team: %v", err)
	}
	now = now.Add(2 * time.Second)
	c := open()
	defer c.Close()
	settled, err := call(c, "ping", YanFireBattleArgs{})
	if err != nil {
		t.Fatal(err)
	}
	team := settled.(map[string]any)["myTeamList"].([]*YanFireTeam)[0]
	if team.CurTile != 1074 || team.Count != 75 || team.EndMS != 0 {
		t.Fatalf("arrival lost: %+v", team)
	}
	tile, err := call(c, "getTileInfoList", YanFireBattleArgs{Tiles: []int64{1074}, MyTile: 1074})
	if err != nil {
		t.Fatal(err)
	}
	if tile.(map[string]any)["tileInfoList"].([]any)[0].(map[string]any)["soldierCount"] != int64(75) {
		t.Fatal("map does not reflect actual troops")
	}
	roles, err := c.TransactionMany(initial, func(roles map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	notice := &YanFireBattleNotice{World: world, Period: e.Sec() - 34*3600 - 3}
	code, push, err := notice.Refresh(roles[world])
	if err != nil || code != 2292003 || push.(map[string]any)["changeList"].([]*YanFireTeam)[0].CurTile != 1074 {
		t.Fatalf("stale notice: %d %v", code, err)
	}
	if path := os.Getenv("YAN_FIRE_BATTLE_FIXTURE"); path != "" {
		out, err := json.Marshal(map[string]any{"enter": enter, "move": moved, "ping": settled, "tiles": tile, "push": push})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, out, 0600); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	reset, err := call(c, "enter", YanFireBattleArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if reset.(map[string]any)["myTeamList"].([]*YanFireTeam)[0].Count != 0 {
		t.Fatal("old team carried to next week")
	}
	roles, err = c.TransactionMany(initial, func(roles map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	code, _, err = notice.Refresh(roles[world])
	if err != nil || code != 0 {
		t.Fatal("old period push was not dropped")
	}
}
