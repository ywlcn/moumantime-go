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

func TestSkyBattleSettleDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-settle-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: time.Now().UnixNano() % 1000000000000, Account: world, Attributes: map[string]any{}}
	}}
	accounts := []string{}
	for i := 0; i < 3; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000+int64(i), account)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(1024, 1), 102001)
		makers[account] = func() *storage.Role { return r }
		accounts = append(accounts, account)
	}
	if _, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i := 0; i < 2; i++ {
			if _, _, err := e.SkyBattleTeamCommand(rs[world], rs[accounts[i]], "createTeam", gameconfig.Row{"activityId": 805, "teamName": fmt.Sprintf("settle%d", i)}); err != nil {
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
	args := gameconfig.Row{"activityId": 805}
	claim := func(s *storage.Store, index int, rollback bool) (any, error) {
		var out any
		_, err := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.SkyBattleRoomSettle(rs[world], rs[accounts[index]], args)
			if err != nil {
				return err
			}
			if rollback {
				return errors.New("forced settle rollback")
			}
			return nil
		})
		return out, err
	}
	if _, err := claim(a, 0, false); !IsRefusal(err) {
		t.Fatal("premature", err)
	}
	now = time.Unix(start+4*86400, 0)
	if _, err := claim(a, 0, true); err == nil {
		t.Fatal("rollback missing")
	}
	if _, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, _ := readPrivate[*SkyBattleSettlement](rs[world], skyBattleSettleKey)
		if v != nil || Get(rs[accounts[0]], Key(13005, 179001)) != 0 {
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
			if i%2 == 1 {
				s = b
			}
			if _, err := claim(s, 0, false); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	out, err := claim(a, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["mySettleScore"] != int64(8) {
		t.Fatal(out)
	} // both untouched teams tie rank 1
	if _, err = claim(a, 2, false); !IsRefusal(err) {
		t.Fatal("outsider", err)
	}
	args["roomId"] = int64(999)
	if _, err = claim(a, 0, false); !IsRefusal(err) {
		t.Fatal("wrong room", err)
	}
	delete(args, "roomId")
	c := open()
	defer c.Close()
	if _, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		if Get(r, Key(13005, 179001)) != 8 {
			t.Fatal("duplicate/missing grant", Get(r, Key(13005, 179001)))
		}
		if err := e.SkyBattleDisplayPeriod(r); err != nil {
			return err
		}
		if err := e.SkyBattleScoreDisplayAck(r, Key(7329, 805), 3); err != nil {
			return err
		}
		v, err := e.SkyBattleRoomQuery(rs[world], r, "getRoomList", gameconfig.Row{"activityId": 805})
		if err != nil {
			return err
		}
		if !v.(map[string]any)["roomList"].([]any)[0].(map[string]any)["finished"].(bool) {
			t.Fatal("not finished")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+7*86400+100, 0)
	if _, err = claim(c, 0, false); !IsRefusal(err) {
		t.Fatal("crossweek", err)
	}
	if _, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		if err := e.SkyBattleDisplayPeriod(r); err != nil {
			return err
		}
		if Get(r, Key(7329, 805)) != 0 || Get(r, Key(13005, 179001)) != 8 {
			t.Fatal("period reset assets")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
