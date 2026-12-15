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

func TestJoyLifeWorshipDurability(t *testing.T) {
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
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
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
	prefix := fmt.Sprintf("joy-worship-%d", time.Now().UnixNano())
	world := prefix + "-world"
	champ := prefix + "-champ"
	voter := prefix + "-voter"
	outsider := prefix + "-outsider"
	server := time.Now().UnixMilli()
	makers := map[string]func() *storage.Role{}
	for i, account := range []string{world, champ, voter, outsider} {
		id := int64(100 + i)
		acc := account
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: acc, Attributes: map[string]any{}}
			r.Set(1061, server)
			r.Set(Key(2004, 5150), true)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, acc := range []string{champ, voter} {
			if _, er := e.JoyLifePracticeCommand(rs[acc], "getUserDataForEnterActivity", 814); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, acc string, abort bool) (any, error) {
		roles, er := s.RankingRoles()
		if er != nil {
			return nil, er
		}
		var out any
		_, er = s.TransactionMany(map[string]func() *storage.Role{world: makers[world], acc: makers[acc]}, func(rs map[string]*storage.Role) error {
			var e2 error
			out, e2 = e.JoyLifeWorship(rs[world], rs[acc], roles, 814)
			if e2 == nil && abort {
				return errors.New("forced")
			}
			return e2
		})
		return out, er
	}
	if _, err = call(a, voter, false); !IsRefusal(err) {
		t.Fatal("early", err)
	}
	start, end, show := e.activityPeriod()
	now = time.Unix(end+1, 0)
	if _, err = call(a, voter, true); err == nil || IsRefusal(err) {
		t.Fatal("rollback", err)
	}
	r, _ := a.LoadOrCreate(voter, makers[voter])
	if Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("rollback leaked")
	}
	results := make(chan error, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := call(s, voter, false)
			results <- er
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for er := range results {
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate grants", wins)
	}
	for _, acc := range []string{champ, outsider} {
		if _, err = call(a, acc, false); !IsRefusal(err) {
			t.Fatal("ineligible", acc, err)
		}
	}
	c := open()
	defer c.Close()
	if _, err = call(c, voter, false); !IsRefusal(err) {
		t.Fatal("reopen duplicate", err)
	}
	saved, err := c.LoadOrCreate(voter, makers[voter])
	if err != nil {
		t.Fatal(err)
	}
	if Get(saved, Key(13005, 101000)) != 1 || Get(saved, Key(17180, start*1000)) != 1 {
		t.Fatal("missing real award/claim", saved.Attributes)
	}
	roles, _ := c.RankingRoles()
	shared, _ := c.LoadOrCreate(world, makers[world])
	rank, err := e.JoyLifePowerRank(shared, saved, roles, 1201, 0)
	if err != nil {
		t.Fatal(err)
	}
	var list struct{ RankTemp []JoyLifePowerRow }
	if err = json.Unmarshal([]byte(rank.RankMsg.RankList), &list); err != nil || len(list.RankTemp) != 2 || list.RankTemp[0].PlayerID != 101 || rank.RankMsg.MyRank != 2 {
		t.Fatal(rank, err)
	}
	// Mutation of input snapshots after freeze must not alter the durable result.
	for _, r := range roles {
		r.Set(1061, server+1)
	}
	again, err := e.JoyLifePowerRank(shared, saved, roles, 1201, 0)
	if err != nil || again.RankMsg.RankList != rank.RankMsg.RankList {
		t.Fatal("unfrozen", err)
	}
	now = time.Unix(show, 0)
	if _, err = call(c, voter, false); !IsRefusal(err) {
		t.Fatal("old period", err)
	}
}
