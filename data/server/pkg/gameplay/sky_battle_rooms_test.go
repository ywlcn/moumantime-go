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

func TestSkyBattleRoomsDurableRealTeams(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-rooms-%d", time.Now().UnixNano())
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
	forced := errors.New("rollback rooms")
	query := func(s *storage.Store, op string, args gameconfig.Row, rollback bool) (any, error) {
		args["activityId"] = 805
		var out any
		_, err := s.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[0]: makers[accounts[0]]}, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.SkyBattleRoomQuery(rs[world], rs[accounts[0]], op, args)
			if er != nil {
				return er
			}
			if rollback {
				return forced
			}
			return nil
		})
		return out, err
	}
	out, err := query(a, "getRoomList", gameconfig.Row{}, false)
	if err != nil || len(out.(map[string]any)["roomList"].([]any)) != 0 {
		t.Fatal("premature rooms", out, err)
	}
	now = time.Unix(start+49*3600, 0)
	if _, err = query(a, "getRoomList", gameconfig.Row{}, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	roomIDs := make(chan int64, 12)
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 != 0 {
				s = b
			}
			v, er := query(s, "getRoomList", gameconfig.Row{}, false)
			if er != nil {
				errs <- er
				return
			}
			rows := v.(map[string]any)["roomList"].([]any)
			if len(rows) != 2 {
				errs <- fmt.Errorf("rooms %d", len(rows))
				return
			}
			roomIDs <- rows[0].(map[string]any)["roomId"].(int64)
		}(i)
	}
	wg.Wait()
	close(errs)
	close(roomIDs)
	for er := range errs {
		t.Error(er)
	}
	var first int64
	for id := range roomIDs {
		if first == 0 {
			first = id
		}
		if first != id {
			t.Fatal("duplicated assignment")
		}
	}
	detail, err := query(a, "getRoomDetail", gameconfig.Row{"roomId": first, "timeId": 3}, false)
	if err != nil {
		t.Fatal(err)
	}
	rows := detail.(map[string]any)["teamList"].([]any)
	if len(rows) != 8 {
		t.Fatal(rows)
	}
	for _, raw := range rows {
		r := raw.(map[string]any)
		if r["totalPower"].(int64) <= 0 || r["roomRank"].(int64) != 1 || r["settleScore"].(int64) != 0 {
			t.Fatal("invalid tied initial rank or fabricated settlement", r)
		}
	}
	if _, err = query(a, "getRoomList", gameconfig.Row{"timeId": 4}, false); !IsRefusal(err) {
		t.Fatal("unearned knockout", err)
	}
	c := open()
	defer c.Close()
	v, err := query(c, "getRoomDetail", gameconfig.Row{"roomId": first}, false)
	if err != nil || len(v.(map[string]any)["teamList"].([]any)) != 8 {
		t.Fatal("reopen", err)
	}
	now = time.Unix(start+7*86400+25*3600, 0)
	if _, err = query(a, "getRoomDetail", gameconfig.Row{"roomId": first}, false); !IsRefusal(err) {
		t.Fatal("stale room", err)
	}
}
