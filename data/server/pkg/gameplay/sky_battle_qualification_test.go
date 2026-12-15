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

func TestSkyBattleQualificationDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+86400+100, 0)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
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
	prefix := fmt.Sprintf("sky-qualify-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: time.Now().UnixNano() % 1000000000000, Account: world, Attributes: map[string]any{}}
	}}
	accounts := []string{}
	base := time.Now().UnixNano() % 1000000000000
	for i := 0; i < 40; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		r := teamPveTestRole(t, e, base+int64(i), account)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(1024, 1), 102001)
		makers[account] = func() *storage.Role { return r }
		accounts = append(accounts, account)
	}
	if _, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			if _, _, err := e.SkyBattleTeamCommand(rs[world], rs[account], "createTeam", gameconfig.Row{"activityId": 805, "teamName": fmt.Sprintf("qualify%d", i)}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+2*86400+100, 0)
	if _, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, err := e.SkyBattleRoomQuery(rs[world], rs[accounts[0]], "getRoomList", gameconfig.Row{"activityId": 805})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	subset := map[string]func() *storage.Role{world: makers[world], accounts[0]: makers[accounts[0]]}
	query := func(s *storage.Store, rollback bool) (any, error) {
		var out any
		_, err := s.TransactionMany(subset, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.SkyBattleRoomQuery(rs[world], rs[accounts[0]], "getRoomList", gameconfig.Row{"activityId": 805, "timeId": 5})
			if err != nil {
				return err
			}
			if rollback {
				return errors.New("forced rollback")
			}
			return nil
		})
		return out, err
	}
	if _, err := query(a, false); !IsRefusal(err) {
		t.Fatal("early qualification", err)
	}
	now = time.Unix(start+4*86400, 0)
	if _, err := query(a, true); err == nil {
		t.Fatal("rollback missing")
	}
	if _, err := a.TransactionMany(subset, func(rs map[string]*storage.Role) error {
		v, _ := readPrivate[*SkyBattleQualification](rs[world], skyBattleQualificationKey)
		if v != nil {
			t.Fatal("rollback leaked")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 > 0 {
				s = b
			}
			if _, err := query(s, false); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	if _, err := c.TransactionMany(subset, func(rs map[string]*storage.Role) error {
		v, err := e.skyBattleQualification(rs[world])
		if err != nil {
			return err
		}
		if len(v.FinalRoom.Teams) != 8 {
			t.Fatal("final size", len(v.FinalRoom.Teams))
		}
		for i, idx := range []int{0, 1, 8, 9, 16, 17, 24, 25} {
			if v.FinalRoom.Teams[i].Team.Members[0].PlayerID != base+int64(idx) {
				t.Fatal("unstable qualifier", i)
			}
		}
		detail, err := e.SkyBattleRoomQuery(rs[world], rs[accounts[0]], "getRoomDetail", gameconfig.Row{"activityId": 805, "timeId": 5, "roomId": v.FinalRoom.ID})
		if err != nil {
			return err
		}
		if detail.(map[string]any)["settled"] != false {
			t.Fatal("fabricated result")
		}
		out, err := e.SkyBattleRoomSettle(rs[world], rs[accounts[0]], gameconfig.Row{"activityId": 805})
		if err != nil {
			return err
		}
		if out.(map[string]any)["promoted"] != true || out.(map[string]any)["settleTopN"] != int64(8) {
			t.Fatal("promotion mismatch", out)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The fifth room's top candidate loses only the documented global eight cutoff.
	if _, err := c.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[32]: makers[accounts[32]]}, func(rs map[string]*storage.Role) error {
		out, err := e.SkyBattleRoomSettle(rs[world], rs[accounts[32]], gameconfig.Row{"activityId": 805})
		if err != nil {
			return err
		}
		if out.(map[string]any)["promoted"] != false {
			t.Fatal("global cutoff bypass")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+7*86400+100, 0)
	if _, err := query(c, false); !IsRefusal(err) {
		t.Fatal("stale next week qualification", err)
	}
}
