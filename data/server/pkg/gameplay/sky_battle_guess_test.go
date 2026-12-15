package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSkyBattleGuessDurable(t *testing.T) {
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

	var picks []int64
	if _, err := c.TransactionMany(subset, func(rs map[string]*storage.Role) error {
		v, er := e.skyBattleQualification(rs[world])
		if er != nil {
			return er
		}
		for _, row := range v.FinalRoom.Teams[:3] {
			picks = append(picks, row.Team.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	request := func(st *storage.Store, op string, ids []int64, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(subset, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.SkyBattleGuess(rs[world], rs[accounts[0]], op, 805, 1, ids)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("forced guess rollback")
			}
			return nil
		})
		return out, er
	}
	if _, er := request(c, "setGuess", []int64{picks[0], picks[0], picks[1]}, false); !IsRefusal(er) {
		t.Fatal("duplicate team allowed", er)
	}
	if _, er := request(c, "setGuess", picks, true); er == nil {
		t.Fatal("selection rollback")
	}
	v, er := request(c, "getGuess", nil, false)
	if er != nil || v.(map[string]any)["guessed"] != false {
		t.Fatal("rollback leaked", v, er)
	}
	if _, er = request(c, "setGuess", picks, false); er != nil {
		t.Fatal(er)
	}
	now = time.Unix(start+4*86400+3601, 0)
	if _, er = request(c, "setGuess", picks, false); !IsRefusal(er) {
		t.Fatal("late selection", er)
	}
	now = time.Unix(start+5*86400+1, 0)
	if _, er = request(c, "guessReward", nil, true); er == nil {
		t.Fatal("claim rollback")
	}
	var wins atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := c
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 != 0 {
				st = b
			}
			_, er := request(st, "guessReward", nil, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate reward", wins.Load())
	}
	if _, er = c.TransactionMany(subset, func(rs map[string]*storage.Role) error {
		if Get(rs[accounts[0]], Key(13005, 101000)) != 3 {
			t.Fatal("wrong reward")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	c.Close()
	reopened := open()
	defer reopened.Close()
	v, er = request(reopened, "getGuess", nil, false)
	if er != nil || v.(map[string]any)["rewardReceived"] != true {
		t.Fatal("receipt reopen", v, er)
	}
	now = time.Unix(start+7*86400+100, 0)
	if _, err := query(reopened, false); !IsRefusal(err) {
		t.Fatal("stale next week qualification", err)
	}
}
