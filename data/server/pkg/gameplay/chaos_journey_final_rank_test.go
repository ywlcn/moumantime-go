package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChaosJourneyFinalRankDurable(t *testing.T) {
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
			r.Set(Key(13005, 176050), 2)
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
	guilds := map[string]int64{}
	baseline := int64(0)
	must(tx(a, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			r := rs[account]
			_, err := e.UnionCommand(rs[world], rs, r, "create", map[string]any{"name": fmt.Sprintf("攻城%d盟", i), "declare": "隔离测试", "flag": 1, "randAdd": true})
			if err != nil {
				return err
			}
			guilds[account] = Get(r, 1052)
		}
		baseline = Get(rs[accounts[0]], Key(13005, 101000))
		_, err := e.ChaosJourneyCityList(rs[world], rs[accounts[0]], 818, 1, 1)
		return err
	}))
	attack := func(s *storage.Store, account string, target int64, abort bool) error {
		return tx(s, func(rs map[string]*storage.Role) error {
			v, err := e.ChaosJourneyCityAttack(rs[world], rs[account], 818, target, 0)
			if err != nil {
				return err
			}
			m := v.(map[string]any)
			if m["damage"] != int64(1000) || m["killSoldier"] != int64(1) || m["targetCurHp"] != "0" {
				return fmt.Errorf("bad battle result %v", m)
			}
			if abort {
				return errors.New("injected rollback")
			}
			return nil
		})
	}
	rank := func(rs map[string]*storage.Role, kind int64) (*ActivityRankListResult, error) {
		return e.ChaosFinalRank(rs[world], rs[accounts[0]], rs, kind, 0)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		v, err := rank(rs, 2211)
		if err != nil {
			return err
		}
		if v.RankMsg.RankList != "{\"rankInfo\":[]}" {
			return fmt.Errorf("fake initial ranking %s", v.RankMsg.RankList)
		}
		return nil
	}))
	now = period + 6*86400
	if err := tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.ChaosWorship(rs[world], rs[accounts[0]], rs)
		return er
	}); !IsRefusal(err) {
		t.Fatal("empty champion award", err)
	}
	// Refused no-champion transaction rolls back empty freeze; test clock resumes fight phase.
	now = period + 2*86400
	must(attack(a, accounts[0], guilds[accounts[2]], false))
	must(tx(a, func(rs map[string]*storage.Role) error {
		v, err := rank(rs, 2211)
		if err != nil {
			return err
		}
		if v.RankMsg.MyValue != "1" || v.RankMsg.MyRank != 1 {
			return fmt.Errorf("actual kill ranking %+v", v)
		}
		v, err = rank(rs, 2212)
		if err != nil {
			return err
		}
		if v.RankMsg.MyValue != "1000" {
			return fmt.Errorf("actual glory ranking %+v", v)
		}
		_, err = e.ChaosWorship(rs[world], rs[accounts[0]], rs)
		if !IsRefusal(err) {
			return fmt.Errorf("early worship accepted")
		}
		return nil
	}))
	now = period + 6*86400
	rollback := errors.New("injected worship failure")
	if err := tx(a, func(rs map[string]*storage.Role) error {
		if _, er := e.ChaosWorship(rs[world], rs[accounts[0]], rs); er != nil {
			return er
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		f, er := readPrivate[*ChaosFinalBook](rs[world], chaosFinalKey)
		if er != nil {
			return er
		}
		if f != nil || Get(rs[accounts[0]], 14326) != 0 {
			return fmt.Errorf("rollback leaked freeze/receipt")
		}
		if Get(rs[accounts[0]], Key(13005, 101000)) != baseline+1 {
			return fmt.Errorf("rollback leaked award")
		}
		return nil
	}))
	var success atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			err := tx(st, func(rs map[string]*storage.Role) error {
				_, er := e.ChaosWorship(rs[world], rs[accounts[0]], rs)
				return er
			})
			if err == nil {
				success.Add(1)
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatal("duplicate worship", success.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		if Get(rs[accounts[0]], Key(13005, 101000)) != baseline+2 || Get(rs[accounts[0]], 14326) != now {
			return fmt.Errorf("durable award mismatch")
		}
		v, er := rank(rs, 2211)
		if er != nil {
			return er
		}
		if v.RankMsg.MyValue != "1" {
			return fmt.Errorf("frozen rank missing")
		}
		rs[accounts[0]].Set(14326, 0)
		if _, er = e.ChaosWorship(rs[world], rs[accounts[0]], rs); !IsRefusal(er) {
			return fmt.Errorf("client timestamp reset duplicated award")
		}
		return nil
	}))
	// Real leader name change after settlement must not rewrite champion snapshot.
	must(tx(c, func(rs map[string]*storage.Role) error {
		rs[accounts[0]].Set(7001, "changed after settlement")
		v, er := rank(rs, 2211)
		if er != nil {
			return er
		}
		if strings.Contains(v.RankMsg.RankList, "changed after settlement") {
			return fmt.Errorf("frozen champion mutated")
		}
		return nil
	}))
	now = period + 7*86400 + 6*86400
	if err := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.ChaosWorship(rs[world], rs[accounts[0]], rs)
		return er
	}); !IsRefusal(err) {
		t.Fatal("old champion carried to new week", err)
	}
}
