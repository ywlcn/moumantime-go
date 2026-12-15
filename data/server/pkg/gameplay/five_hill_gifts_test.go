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

func TestFiveHillGiftsPersistedPurchaseConcurrency(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	begin := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC).Unix()
	now := begin + 60
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	base := fmt.Sprintf("stage2-a-five-hill-%d", time.Now().UnixNano())
	buyer, peer, world := base+"-buy", base+"-peer", "\x00"+base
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
	maker := func(account string, id int64) func() *storage.Role {
		return func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(1061, 1)
			r.Set(Key(2004, 5037), 1)
			return r
		}
	}
	makers := map[string]func() *storage.Role{buyer: maker(buyer, 882025863001), peer: maker(peer, 882025863002), world: maker(world, 9000000000863)}
	tx := func(s *storage.Store, fn func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, fn)
		return er
	}
	// Test-only product and period; no operational offer or purchase is installed.
	p := FiveHillGifts{Begin: begin, End: begin + 86400, ShowEnd: begin + 172800, Server: 1, EnergyItem: 137012, EnergyCount: 1, Offers: map[int64]bool{140003432: false}, Members: map[int64]FiveHillGiftMember{882025863001: {Account: buyer, Union: 88}, 882025863002: {Account: peer, Union: 88}}}
	if er := tx(a, func(rs map[string]*storage.Role) error { return writePrivate(rs[world], fiveHillGiftKey, p) }); er != nil {
		t.Fatal(er)
	}
	if er := tx(a, func(rs map[string]*storage.Role) error { return e.FiveHillSyncGiftPurchases(rs[world], rs[buyer]) }); !IsRefusal(er) {
		t.Fatal("missing paid state accepted", er)
	}
	abort := errors.New("injected rollback")
	paid := func(rs map[string]*storage.Role) error {
		if er := writePrivate(rs[buyer], "activity:863", &ActivityProgress{Period: begin, Joined: true, Union: 88, Buys: map[string]int64{"140003432": 1}}); er != nil {
			return er
		}
		return e.FiveHillSyncGiftPurchases(rs[world], rs[buyer])
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := paid(rs); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.FiveHillGiftCommand(rs[world], rs[peer], "getUnionEnergy", 863)
		return er
	}); !IsRefusal(er) {
		t.Fatal("rolled-back purchase gifted", er)
	}
	if er := tx(a, paid); er != nil {
		t.Fatal(er)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := tx(s, func(rs map[string]*storage.Role) error { return e.FiveHillSyncGiftPurchases(rs[world], rs[buyer]) }); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	var ok, refused atomic.Int64
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := tx(s, func(rs map[string]*storage.Role) error {
				_, er := e.FiveHillGiftCommand(rs[world], rs[peer], "getUnionEnergy", 863)
				return er
			})
			if er == nil {
				ok.Add(1)
			} else if IsRefusal(er) {
				refused.Add(1)
			} else {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if ok.Load() != 1 || refused.Load() != 15 {
		t.Fatal(ok.Load(), refused.Load())
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(peer, makers[peer])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 137012)) != 1 {
		t.Fatal("duplicate energy", Get(r, Key(13005, 137012)))
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.FiveHillGiftCommand(rs[world], rs[buyer], "getUnionEnergy", 863)
		return er
	}); er != nil {
		t.Fatal("buyer shares own alliance gift", er)
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		v, er := e.FiveHillGiftCommand(rs[world], rs[peer], "getMallBuyMemberInfo", 863)
		if er != nil {
			return er
		}
		list := v.(map[string]any)["buyInfoList"].([]any)
		if len(list) != 1 || list[0].(map[string]any)["cnt"] != int64(1) {
			t.Fatal(v)
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	now = p.ShowEnd
	if er := tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.FiveHillGiftCommand(rs[world], rs[peer], "getUnionEnergy", 863)
		return er
	}); !IsRefusal(er) {
		t.Fatal("expired gift allowed", er)
	}
}
