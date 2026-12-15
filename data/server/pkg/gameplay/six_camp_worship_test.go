package gameplay

import (
	"encoding/json"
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

func TestSixCampWorshipConcurrentRecovery(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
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
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("six-worship-%d-world", stamp)
	accounts := []string{fmt.Sprintf("six-worship-%d-champion", stamp), fmt.Sprintf("six-worship-%d-one", stamp), fmt.Sprintf("six-worship-%d-two", stamp)}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, acc := range accounts {
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(Key(2004, 1034), 1)
			r.Set(Key(2021, 1), 101)
			r.Set(Key(55099, 1), 10000)
			r.Set(5001, 1)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	args := gameconfig.Row{"activityId": 812}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		g := &UnionData{ID: 71, Name: "Actual", Leader: rs[accounts[0]].ID, Members: map[int64]UnionMember{}}
		for _, acc := range accounts {
			r := rs[acc]
			g.Members[r.ID] = UnionMember{ID: r.ID, Account: acc}
		}
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: g}}); er != nil {
			return er
		}
		for _, acc := range accounts {
			if _, er := e.SixCampBase(rs[world], rs[acc], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
				return er
			}
		}
		if _, er := e.SixCampWorship(rs[world], rs[accounts[1]], rs, args); !IsRefusal(er) {
			return errors.New("early worship")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+144*3600+61, 0)
	if err = tx(a, func(rs map[string]*storage.Role) error {
		out := map[string]any{}
		if er := e.SixCampSettlementProject(rs[world], rs[accounts[1]], out); er != nil {
			return er
		}
		if out["firstUnionMasterId"] != rs[accounts[0]].ID || out["canWorship"] != true {
			return errors.New("actual champion missing")
		}
		if _, er := e.SixCampWorship(rs[world], rs[accounts[0]], rs, args); !IsRefusal(er) {
			return errors.New("self reward")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("forced rollback")
	if err = tx(a, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampWorship(rs[world], rs[accounts[1]], rs, args); er != nil {
			return er
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			er := tx(store, func(rs map[string]*storage.Role) error {
				_, err := e.SixCampWorship(rs[world], rs[accounts[1]], rs, args)
				return err
			})
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate worship", wins.Load())
	}
	c := open()
	defer c.Close()
	for _, acc := range accounts[:2] {
		r, er := c.LoadOrCreate(acc, makers[acc])
		if er != nil || Get(r, Key(13005, 101000)) != 1 {
			t.Fatal("non atomic or duplicate award", er)
		}
	}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		out := map[string]any{}
		if er := e.SixCampSettlementProject(rs[world], rs[accounts[1]], out); er != nil {
			return er
		}
		if out["canWorship"] != false {
			return errors.New("repeat eligible")
		}
		_, er := e.SixCampWorship(rs[world], rs[accounts[1]], rs, args)
		if !IsRefusal(er) {
			return errors.New("repeat rewarded")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("SIX_WORSHIP_SEED"); out != "" {
		raw, er := json.Marshal(map[string]any{"account": accounts[2], "peer": accounts[1], "champion": accounts[0], "world": world, "now": now.Unix()})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	if err = tx(a, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampWorship(rs[world], rs[accounts[1]], rs, args); !IsRefusal(er) {
			return errors.New("old participation reused")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
