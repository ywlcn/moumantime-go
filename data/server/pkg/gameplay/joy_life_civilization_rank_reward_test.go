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

func TestJoyLifeCivilRankRewardDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, er = storage.OpenConfig(c)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	prefix := fmt.Sprintf("joy-civil-battle-rank-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 4; i++ {
		n := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, n)
		id := base + 4*i
		if i == 3 {
			id++
		}
		makers[n] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: n, Attributes: map[string]any{"1061": int64(1), "7001": "治理修士"}}
			r.Set(Key(2004, 5150), true)
			r.Set(Key(2004, 116), true)
			r.Set(5015, 1)
			r.Set(Key(13005, 101000), 10000)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[n], rs, "enterSectMount", gameconfig.Row{"activityId": 816}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.JoyLifeCivilBattleRank(rs[world], rs[names[0]], 1204, 100, "getRank")
		if er != nil {
			return er
		}
		r := v.(*RankResult)
		if len(r.List) != 0 || r.MyRank != 0 {
			return errors.New("fabricated prebattle rank")
		}
		st, er := e.JoyLifeCivilBattleRank(rs[world], rs[names[0]], 1205, 100, "rankState")
		if er != nil {
			return er
		}
		if st.(map[string]any)["param"] != "0" {
			return errors.New("fabricated qualification")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, n, op string, args gameconfig.Row) (any, []JoyLifePVPEvent, error) {
		var out any
		var events []JoyLifePVPEvent
		args["activityId"] = 816
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, _, _, events, er = e.JoyLifeCivilPVPLifecycleCommand(rs[world], rs[n], rs, op, args)
			return er
		})
		return out, events, er
	}
	for _, n := range names {
		if _, _, er := call(a, n, "enterPvp", gameconfig.Row{}); er != nil {
			t.Fatal(er)
		}
	}

	for _, n := range []string{names[0], names[3]} {
		if _, _, er := call(a, n, "enterPlace", gameconfig.Row{"placeId": 5}); er != nil {
			t.Fatal(er)
		}
	}
	round, _, _, _ := e.joyCivilPVPClock()
	book := func() *JoyLifePVPBook {
		w, er := a.LoadOrCreate(world, makers[world])
		if er != nil {
			t.Fatal(er)
		}
		bk, er := e.joyCivilPVPBook(w, 1)
		if er != nil {
			t.Fatal(er)
		}
		return bk
	}
	refresh := func(seconds int, indices ...int) {
		now = now.Add(time.Duration(seconds) * time.Second)
		for _, i := range indices {
			if _, _, er := call(a, names[i], "getPlaceInfo", gameconfig.Row{}); er != nil {
				t.Fatal(er)
			}
		}
	}
	refresh(20, 0, 3)
	r := book().Rounds[round]
	if r.Territories[5].Owner != 0 {
		t.Fatal("tie captured")
	}
	if _, _, er := call(a, names[1], "enterPlace", gameconfig.Row{"placeId": 5}); er != nil {
		t.Fatal(er)
	}
	refresh(20, 0, 3)
	refresh(20, 0, 3)
	r = book().Rounds[round]
	camp := r.Members[base].Camp
	enemy := r.Members[base+13].Camp
	if r.Territories[5].Progress[camp] != 30000 {
		t.Fatal("lease boundary not accounted", r.Territories[5])
	}
	refresh(0, 1)
	refresh(20, 0, 1, 3)
	r = book().Rounds[round]
	if r.Territories[5].Progress[camp] != 50000 {
		t.Fatal("resume failed", r.Territories[5])
	}
	now = now.Add(10 * time.Second)
	abort := errors.New("rollback capture")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, _, _, er := e.JoyLifeCivilPVPLifecycleCommand(rs[world], rs[names[0]], rs, "getPlaceInfo", gameconfig.Row{"activityId": 816})
		if er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if book().Rounds[round].Territories[5].Owner != 0 {
		t.Fatal("rollback capture leaked")
	}
	var wg sync.WaitGroup
	fail := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				st = b
			}
			_, _, er := call(st, names[0], "getPlaceInfo", gameconfig.Row{})
			fail <- er
		}(i)
	}
	wg.Wait()
	close(fail)
	for er := range fail {
		if er != nil {
			t.Fatal(er)
		}
	}
	r = book().Rounds[round]
	if r.Territories[5].Owner != camp || r.CampScore[camp] != 200 || r.Members[base].SeizeScore != 100 || r.Members[base+4].SeizeScore != 100 {
		t.Fatal("capture score mismatch", r.Territories[5], r.CampScore)
	}
	refresh(120, 0)
	r = book().Rounds[round]
	if r.CampScore[camp] != 200 {
		t.Fatal("offline minted score")
	}
	if _, _, er := call(a, names[0], "leavePlace", gameconfig.Row{}); er != nil {
		t.Fatal(er)
	}
	refresh(0, 3)
	refresh(20, 3)
	refresh(20, 3)
	refresh(20, 3)
	r = book().Rounds[round]
	if r.Territories[5].Owner != enemy || r.CampScore[enemy] != 200 {
		t.Fatal("enemy takeover failed", r.Territories[5], r.CampScore)
	}
	if _, _, er := call(a, names[0], "enterPlace", gameconfig.Row{"placeId": 5}); er != nil {
		t.Fatal(er)
	}
	if _, _, er := call(a, names[3], "leavePlace", gameconfig.Row{}); er != nil {
		t.Fatal(er)
	}
	refresh(20, 0)
	refresh(20, 0)
	refresh(20, 0)
	r = book().Rounds[round]
	if r.Territories[5].Owner != camp || r.CampScore[camp] != 200 || r.Members[base].Seizes != 2 {
		t.Fatal("repeat occupation minted", r.CampScore, r.Members[base])
	}
	c := open()
	defer c.Close()
	out, _, er := call(c, names[0], "enterPvp", gameconfig.Row{})
	if er != nil {
		t.Fatal(er)
	}
	room := out.(map[string]any)["place"].(map[string]any)
	if gameconfig.Number(room["campId"]) != camp {
		t.Fatal("reopen owner lost")
	}
	// A new territory has 40 seconds of progress at ten seconds before midnight.
	_, _, _, finish := e.joyCivilPVPClock()
	now = time.Unix(finish-50, 0)
	if _, _, er = call(a, names[0], "enterPlace", gameconfig.Row{"placeId": 6}); er != nil {
		t.Fatal(er)
	}
	refresh(20, 0)
	refresh(20, 0)
	if book().Rounds[round].Territories[6].Owner != 0 {
		t.Fatal("premature capture")
	}
	now = time.Unix(finish+301, 0)
	aborted := errors.New("abort end acknowledgement")
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, inner := e.JoyLifeCivilPVPEnd(rs[world], rs[names[0]], 816); inner != nil {
			return inner
		}
		return aborted
	})
	if !errors.Is(er, aborted) || book().Rounds[round].Ended || book().Read[base] != 0 {
		t.Fatal("failed commit leaked end state", er)
	}
	pending := func(st *storage.Store, name string) bool {
		var yes bool
		_, err := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			yes, er = e.JoyLifeCivilPVPEndPending(rs[world], rs[name])
			return er
		})
		if err != nil {
			t.Fatal(err)
		}
		return yes
	}
	if !pending(c, names[0]) {
		t.Fatal("missing real unread round")
	}
	r = book().Rounds[round]
	if !r.Ended || r.Territories[6].Owner != 0 || r.Territories[6].Progress[camp] != 50000 {
		t.Fatal("midnight lease not capped", r.Territories[6])
	}
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				st = b
			}
			_, err := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				v, er := e.JoyLifeCivilPVPEnd(rs[world], rs[names[0]], 816)
				if er != nil {
					return er
				}
				rows := v.(map[string]any)["endDataList"].([]any)
				if len(rows) != 1 {
					return fmt.Errorf("missing end rows %v", v)
				}
				row := rows[0].(map[string]any)
				if gameconfig.Number(row["score"]) != 100 || row["bestPerformance"].(map[string]any)["kill"] == nil {
					return fmt.Errorf("bad actual participant result %v", row)
				}
				v4, rankErr := e.JoyLifeCivilBattleRank(rs[world], rs[names[0]], 1204, 100, "getRank")
				if rankErr != nil {
					return rankErr
				}
				personal := v4.(*RankResult)
				if personal.MyValue != 100 || personal.MyRank < 1 || len(personal.List) != 3 {
					return fmt.Errorf("personal rank %+v", personal)
				}
				v5, rankErr := e.JoyLifeCivilBattleRank(rs[world], rs[names[0]], 1205, 100, "list")
				if rankErr != nil {
					return rankErr
				}
				campRank := v5.(*ActivityRankListResult)
				if campRank.RankMsg.MyValue != "200" || campRank.RankMsg.MyRank < 1 {
					return fmt.Errorf("camp rank %+v", campRank)
				}
				state, rankErr := e.JoyLifeCivilBattleRank(rs[world], rs[names[0]], 1205, 100, "rankState")
				if rankErr != nil {
					return rankErr
				}
				if state.(map[string]any)["param"] != "1" {
					return fmt.Errorf("missing qualification %+v", state)
				}
				return nil
			})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	fresh := open()
	defer fresh.Close()
	if pending(fresh, names[0]) {
		t.Fatal("read state lost on reopen")
	}
	if !pending(fresh, names[3]) {
		t.Fatal("read state crossed player")
	}
	// Once frozen, a subsequent request cannot accrue the remaining ten seconds.
	if _, _, er = call(a, names[0], "enterPvp", gameconfig.Row{}); er != nil {
		t.Fatal(er)
	}
	if book().Rounds[round].Territories[6].Owner != 0 {
		t.Fatal("frozen prior round changed")
	}
	t.Log("actual capture scores, ended round, midnight cap, rollback, 12 concurrent acknowledgements, independent reader and reopen passed")

	// Three real rankings: pre-settlement refusal, rollback, atomic claim and reopen.
	claim := func(st *storage.Store, tid int64, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, x := e.JoyLifeCivilRankReward(rs[world], rs[names[0]], rs, tid, true)
			if x == nil && abort {
				return aborted
			}
			return x
		})
		return er
	}
	if er := claim(a, 1204, false); !IsRefusal(er) {
		t.Fatal("early claim", er)
	}
	_, end, _ := e.activityPeriod()
	now = time.Unix(end+1, 0)
	var goldBefore int64
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		goldBefore = Get(rs[names[0]], Key(13005, 101000))
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	var expected int64
	for _, tid := range []int64{1201, 1204, 1205} {
		if er := claim(a, tid, true); !errors.Is(er, aborted) {
			t.Fatal("claim rollback", tid, er)
		}
		results := make(chan error, 12)
		for i := 0; i < 12; i++ {
			go func(i int) {
				st := a
				if i%2 != 0 && os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
					st = b
				}
				results <- claim(st, tid, false)
			}(i)
		}
		count := 0
		for i := 0; i < 12; i++ {
			er := <-results
			if er == nil {
				count++
			} else if !IsRefusal(er) {
				t.Fatal(er)
			}
		}
		if count != 1 {
			t.Fatal("duplicate claim", tid, count)
		}
		_, er := fresh.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			out, x := e.JoyLifeCivilRankReward(rs[world], rs[names[0]], rs, tid, false)
			if x != nil {
				return x
			}
			if out.(map[string]any)["reward"] != true || Get(rs[names[0]], Key(2017, 816*10000+tid)) != 1 {
				t.Fatal("claim receipt lost", out)
			}
			receipt, x := readPrivate[*joyCivilRankReceipt](rs[names[0]], fmt.Sprintf("joy-life:civilization:816:rank-receipt:%d", tid))
			if x != nil {
				return x
			}
			if receipt == nil || receipt.Amount <= 0 || receipt.Rank < 1 || receipt.Value <= 0 {
				t.Fatal("unearned receipt", receipt)
			}
			expected += receipt.Amount
			if Get(rs[names[0]], Key(13005, 101000)) != goldBefore+expected {
				t.Fatal("reward inventory mismatch")
			}
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
	}
}
