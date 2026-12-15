package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChaosJourneyBootstrapDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	p := fmt.Sprintf("chaos-attack-%d", time.Now().UnixNano())
	world := p + "-world"
	accounts := []string{p + "-one", p + "-two", p + "-target"}
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		initial[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(710000+i)+time.Now().UnixNano()%1000000000000, account)
			r.Set(Key(2004, 8022), 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(2022, 102001), 300)
			r.Set(Key(13005, 101000), 10000)
			r.Set(Key(13005, 176052), 20)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, err := s.TransactionMany(initial, f)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now = period + 100
	must(tx(a, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		v, er := e.ChaosJourneyDetail(r)
		if er != nil {
			return er
		}
		raw, _ := json.Marshal(v)
		if file := os.Getenv("CHAOS_BOOTSTRAP_CONFIG"); file != "" {
			if er = os.WriteFile(file, raw, 0600); er != nil {
				return er
			}
		}
		m := e.ChaosJourneyMain(r).(map[string]any)
		if m["beginTime"] != int64((period+86400)*1000) {
			return fmt.Errorf("prepare stage mismatch")
		}
		if _, er = e.ChaosExploreWithHelp(rs[world], r, "enter", 818, 0, 0, 0); er != nil {
			return er
		}
		if _, er = e.ChaosExploreWithHelp(rs[world], r, "explore", 818, 1, 0, 0); !IsRefusal(er) {
			return fmt.Errorf("preparation exploration accepted")
		}
		return nil
	}))
	now = period + 2*86400

	must(tx(a, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			r := rs[account]
			if i == 0 {
				if _, err := e.UnionCommand(rs[world], rs, r, "create", map[string]any{"name": "求援盟", "declare": "隔离", "flag": 1, "randAdd": true}); err != nil {
					return err
				}
			} else {
				if _, err := e.UnionCommand(rs[world], rs, r, "randomJoin", map[string]any{"unionId": Get(rs[accounts[0]], 1052)}); err != nil {
					return err
				}
			}
			if _, err := e.ChaosExploreWithHelp(rs[world], r, "enter", 818, 0, 0, 0); err != nil {
				return err
			}
		}
		return nil
	}))
	ownerID, created, baseJade := int64(0), int64(0), int64(0)
	discover := func(rs map[string]*storage.Role) error {
		owner := rs[accounts[0]]
		for i := 0; i < 3; i++ {
			if _, err := e.ChaosExploreWithHelp(rs[world], owner, "explore", 818, 1, 0, 0); err != nil {
				return err
			}
			if i < 2 {
				if _, err := e.ChaosExploreWithHelp(rs[world], owner, "executeEvent", 818, 0, 0, 1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		owner := rs[accounts[0]]
		ownerID = owner.ID
		if err := discover(rs); err != nil {
			return err
		}
		if _, err := e.ChaosExploreWithHelp(rs[world], owner, "executeEvent", 818, 0, 0, 1); err != nil {
			return err
		}
		if _, err := e.ChaosHelp(rs[world], owner, nil, "eventAction", 818, 1, 0); err != nil {
			return err
		}
		book, err := e.chaosHelpBook(rs[world])
		if err != nil {
			return err
		}
		created = book.Records[owner.ID].Created
		baseJade = Get(owner, Key(13005, 101000))
		return nil
	}))
	assist := func(db *storage.Store, i int, abort bool) error {
		return tx(db, func(rs map[string]*storage.Role) error {
			if _, err := e.ChaosHelp(rs[world], rs[accounts[i]], rs[accounts[0]], "helpAssist", 818, 0, created); err != nil {
				return err
			}
			if abort {
				return errors.New("assist rollback")
			}
			return nil
		})
	}
	if err := assist(a, 1, true); err == nil || IsRefusal(err) {
		t.Fatal("missing assist rollback", err)
	}
	for helper := 1; helper <= 2; helper++ {
		if helper == 2 {
			if err := assist(a, 2, true); err == nil || IsRefusal(err) {
				t.Fatal("final helper rollback", err)
			}
		}
		var wins atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				db := a
				if i%2 != 0 {
					db = b
				}
				err := assist(db, helper, false)
				if err == nil {
					wins.Add(1)
				} else if !IsRefusal(err) {
					t.Error(err)
				}
			}(i)
		}
		wg.Wait()
		if wins.Load() != 1 {
			t.Fatal("duplicate assistance", wins.Load())
		}
	}
	claim := func(db *storage.Store, abort bool) error {
		return tx(db, func(rs map[string]*storage.Role) error {
			if _, err := e.ChaosHelp(rs[world], rs[accounts[0]], nil, "helpClaim", 818, 0, created); err != nil {
				return err
			}
			if abort {
				return errors.New("claim rollback")
			}
			return nil
		})
	}
	if err := claim(a, true); err == nil || IsRefusal(err) {
		t.Fatal("claim rollback", err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			db := a
			if i%2 != 0 {
				db = b
			}
			err := claim(db, false)
			if err == nil {
				wins.Add(1)
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate help reward", wins.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		owner := rs[accounts[0]]
		book, err := e.chaosHelpBook(rs[world])
		if err != nil {
			return err
		}
		r := book.Records[ownerID]
		if r.HP != 0 || !r.Claimed || len(r.Helpers) != 2 || Get(owner, Key(13005, 101000)) != baseJade+1 {
			return fmt.Errorf("help durable state mismatch")
		}
		for _, a := range accounts[1:] {
			if book.HelpCounts[rs[a].ID] != 1 {
				return fmt.Errorf("help count mismatch")
			}
		}
		state, err := readPrivate[*ChaosJourneyExploreState](owner, chaosJourneyStateKey)
		if err != nil {
			return err
		}
		if state.Event != nil || state.Score != 3 {
			return fmt.Errorf("owner event/score mismatch")
		}
		return nil
	}))
	// Owner direct victory and pending help receipt cannot both grant.
	must(tx(c, discover))
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, err := e.ChaosHelp(rs[world], rs[accounts[0]], nil, "eventAction", 818, 1, 0)
		return err
	}))
	for i := 0; i < 3; i++ {
		now++
		must(tx(c, func(rs map[string]*storage.Role) error {
			_, err := e.ChaosExploreWithHelp(rs[world], rs[accounts[0]], "executeEvent", 818, 0, 0, 1)
			return err
		}))
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		book, err := e.chaosHelpBook(rs[world])
		if err != nil {
			return err
		}
		r := book.Records[ownerID]
		if !r.Claimed {
			return fmt.Errorf("direct win left claimable help")
		}
		if _, err = e.ChaosHelp(rs[world], rs[accounts[0]], nil, "helpClaim", 818, 0, r.Created); !IsRefusal(err) {
			return fmt.Errorf("double award allowed")
		}
		return nil
	}))
	// A skipped event keeps its independently published help; departing helpers lose access.
	must(tx(c, discover))
	for i := 0; i < 2; i++ {
		now++
		must(tx(c, func(rs map[string]*storage.Role) error {
			_, err := e.ChaosExploreWithHelp(rs[world], rs[accounts[0]], "executeEvent", 818, 0, 0, 1)
			return err
		}))
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		if _, err := e.ChaosHelp(rs[world], rs[accounts[0]], nil, "eventAction", 818, 1, 0); err != nil {
			return err
		}
		book, err := e.chaosHelpBook(rs[world])
		if err != nil {
			return err
		}
		created = book.Records[ownerID].Created
		if _, err = e.ChaosHelp(rs[world], rs[accounts[0]], nil, "eventAction", 818, 2, 0); err != nil {
			return err
		}
		_, err = e.UnionCommand(rs[world], rs, rs[accounts[1]], "leave", map[string]any{})
		return err
	}))
	if err := assist(c, 1, false); !IsRefusal(err) {
		t.Fatal("departed helper accepted", err)
	}
	must(assist(c, 2, false))
	must(claim(c, false))
	if err := claim(c, false); !IsRefusal(err) {
		t.Fatal("skipped help duplicate claim", err)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		v, err := e.ChaosJourneyRumor(rs[world], rs[accounts[2]], 818)
		if err != nil {
			return err
		}
		rows := v.(map[string]any)["itemList"].([]ChaosRumor)
		if len(rows) != 3 {
			return fmt.Errorf("public event count %d", len(rows))
		}
		helpers, direct := 0, 0
		for _, r := range rows {
			if r.Help != 0 {
				helpers++
				if r.Help != ownerID || r.Buff != 0 || r.Count != 0 {
					return fmt.Errorf("fake helper reward")
				}
			} else {
				direct++
				if r.Player != ownerID || r.Buff != 101000 || r.Count != 1 {
					return fmt.Errorf("wrong direct public reward")
				}
			}
		}
		if helpers != 2 || direct != 1 {
			return fmt.Errorf("public causes mismatch")
		}
		return nil
	}))

	must(tx(c, func(rs map[string]*storage.Role) error {
		v, er := e.ChaosExploreRank(rs[world], rs[accounts[0]], 0)
		if er != nil {
			return er
		}
		if v.RankMsg.MyRank != 1 || v.RankMsg.MyValue != "9" {
			return fmt.Errorf("actual exploration score mismatch %+v", v)
		}
		return nil
	}))
	now = period + 6*86400
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			db := a
			if i%2 == 1 {
				db = b
			}
			if er := tx(db, func(rs map[string]*storage.Role) error {
				v, er := e.ChaosExploreRank(rs[world], rs[accounts[0]], 0)
				if er != nil {
					return er
				}
				if v.RankMsg.MyValue != "9" {
					return fmt.Errorf("settled exploration changed")
				}
				return nil
			}); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	for _, op := range []string{"explore", "executeEvent"} {
		if er := tx(c, func(rs map[string]*storage.Role) error {
			_, er := e.ChaosExploreWithHelp(rs[world], rs[accounts[0]], op, 818, 1, 0, 1)
			return er
		}); !IsRefusal(er) {
			t.Fatal("display mutation accepted", op, er)
		}
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.ChaosHelp(rs[world], rs[accounts[0]], nil, "helpClaim", 818, 0, created)
		return er
	}); !IsRefusal(er) {
		t.Fatal("display help claim accepted", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.ChaosExploreWithHelp(rs[world], rs[accounts[0]], "enter", 818, 0, 0, 0)
		if er != nil {
			return er
		}
		v, er := e.ChaosExploreRank(rs[world], rs[accounts[0]], 0)
		if er != nil {
			return er
		}
		if v.RankMsg.MyValue != "9" {
			return fmt.Errorf("display entry changed score")
		}
		return nil
	}))
	now = period + 7*86400
	must(tx(c, func(rs map[string]*storage.Role) error {
		v, er := e.ChaosExploreRank(rs[world], rs[accounts[0]], 0)
		if er != nil {
			return er
		}
		if v.RankMsg.MyValue != "0" || v.RankMsg.MyRank != 0 {
			return fmt.Errorf("old exploration score leaked")
		}
		return nil
	}))

}
