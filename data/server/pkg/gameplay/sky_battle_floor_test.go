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

func TestSkyBattleFloorDurableRealTeams(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+25*3600, 0)
	e.Now = func() time.Time { return now }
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
	prefix := fmt.Sprintf("sky-floor-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixNano() % 1000000000000 * 10
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: base + 99, Account: world, Attributes: map[string]any{}}
	}}
	accounts := []string{}
	for i := 0; i < 9; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		r := teamPveTestRole(t, e, base+int64(i), account)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(1024, 1), 102001)
		makers[account] = func() *storage.Role { return r }
		accounts = append(accounts, account)
	}
	if _, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			if _, _, er := e.SkyBattleTeamCommand(rs[world], rs[account], "createTeam", gameconfig.Row{"activityId": 805, "teamName": fmt.Sprintf("room-team-%d", i)}); er != nil {
				return er
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	forced := errors.New("rollback initial room creation")
	query := func(s *storage.Store, index int, op string, args gameconfig.Row, abort bool) (any, error) {
		args["activityId"] = 805
		var out any
		_, err := s.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[index]: makers[accounts[index]]}, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.SkyBattleFloorQuery(rs[world], rs[accounts[index]], op, args)
			if er != nil {
				return er
			}
			if abort {
				return forced
			}
			return nil
		})
		return out, err
	}
	if _, err := query(a, 0, "getFloorDetail", gameconfig.Row{}, false); !IsRefusal(err) {
		t.Fatal("pre-stage floor", err)
	}
	now = time.Unix(start+49*3600, 0)
	if _, err := query(a, 0, "getFloorDetail", gameconfig.Row{}, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	r, _ := b.LoadOrCreate(world, makers[world])
	if len(r.Data[skyBattleRoomKey]) != 0 {
		t.Fatal("room creation rollback leaked")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 != 0 {
				st = b
			}
			v, er := query(st, 0, "getRoomRank", gameconfig.Row{}, false)
			if er != nil {
				t.Error(er)
				return
			}
			rows := v.(map[string]any)["rankList"].([]any)
			if len(rows) != 8 {
				t.Error("invented/missing teams", rows)
			}
			for _, raw := range rows {
				row := raw.(map[string]any)
				if row["rank"] != int64(1) || row["floor"] != int64(1) || row["reachFloorTime"] != int64(0) {
					t.Error("fabricated progress", row)
				}
			}
		}(i)
	}
	wg.Wait()
	v, err := query(a, 0, "getFloorDetail", gameconfig.Row{}, false)
	if err != nil {
		t.Fatal(err)
	}
	first := v.(map[string]any)["roomId"].(int64)
	list := v.(map[string]any)["floorList"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["teamCount"] != int64(8) {
		t.Fatal(v)
	}
	v, err = query(b, 8, "getFloorDetail", gameconfig.Row{}, false)
	if err != nil {
		t.Fatal(err)
	}
	second := v.(map[string]any)["roomId"].(int64)
	if second == first || v.(map[string]any)["floorList"].([]any)[0].(map[string]any)["teamCount"] != int64(1) {
		t.Fatal("different room counts", v)
	}
	if _, err = query(a, 0, "getFloorDetail", gameconfig.Row{"zoneId": 2}, false); !IsRefusal(err) {
		t.Fatal("invalid zone", err)
	}
	if _, err = query(a, 0, "getRoomRank", gameconfig.Row{"roomId": first + 99}, false); !IsRefusal(err) {
		t.Fatal("unknown room", err)
	}
	c := open()
	defer c.Close()
	v, err = query(c, 0, "getRoomRank", gameconfig.Row{"roomId": second}, false)
	if err != nil || len(v.(map[string]any)["rankList"].([]any)) != 1 {
		t.Fatal("reopen explicit room", v, err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		out, _, er := e.SkyBattleTeamCommand(rs[world], rs[accounts[0]], "enter", gameconfig.Row{"activityId": 805})
		if er != nil {
			return er
		}
		if out.(map[string]any)["battleRoomId"] != first {
			return fmt.Errorf("enter omitted actual room")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+7*86400+49*3600, 0)
	if _, err = query(a, 0, "getRoomRank", gameconfig.Row{"roomId": first}, false); !IsRefusal(err) {
		t.Fatal("old-week room exposed", err)
	}
}
