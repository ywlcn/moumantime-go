package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChaosJourneyExchangeDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, er = storage.OpenConfig(cfg)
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
	prefix := fmt.Sprintf("chaos-exchange-%d", time.Now().UnixNano())
	world := prefix + "-world"
	names := []string{prefix + "-owner", prefix + "-buyer1", prefix + "-buyer2"}
	ids := []int64{time.Now().UnixNano() % 1000000000000, 0, 0}
	ids[1] = ids[0] + 1
	ids[2] = ids[0] + 2
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, name := range names {
		initial[name] = func() *storage.Role {
			r := teamPveTestRole(t, e, ids[i], name)
			r.Set(Key(2004, 8022), 1)
			if i == 0 {
				r.Set(Key(13005, 176075), 1)
			} else {
				r.Set(Key(13005, 176076), 1)
			}
			return r
		}
	}
	_, er := a.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{7: {ID: 7, Members: map[int64]UnionMember{}}}}
		for i, name := range names {
			u.Guilds[7].Members[ids[i]] = UnionMember{ID: ids[i], Account: name}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if er != nil {
		t.Fatal(er)
	}
	tx := func(s *storage.Store, i int, op string, offer, want, owner, published int64, abort bool) (any, error) {
		var out any
		_, err := s.TransactionMany(map[string]func() *storage.Role{world: initial[world], names[i]: initial[names[i]]}, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.ChaosExchange(rs[world], rs[names[i]], op, 818, offer, want, owner, published)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return out, err
	}
	if _, er = tx(a, 0, "exchangePublish", 176075, 176076, 0, 0, true); er == nil {
		t.Fatal("rollback missing")
	}
	v, er := tx(a, 0, "exchangePublish", 176075, 176076, 0, 0, false)
	if er != nil {
		t.Fatal(er)
	}
	published := v.(map[string]any)["exchangeInfo"].(ChaosExchangeOffer).Published
	if _, er = tx(a, 1, "exchangeComplete", 0, 176076, ids[0], published, true); er == nil {
		t.Fatal("complete rollback missing")
	}
	var won atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := tx(s, 1+i%2, "exchangeComplete", 0, 176076, ids[0], published, false)
			if err == nil {
				won.Add(1)
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatal("double sale", won.Load())
	}
	if _, er = tx(a, 0, "exchangeCancel", 0, 0, 0, 0, false); !IsRefusal(er) {
		t.Fatal("cancel completed escrow")
	}
	if _, er = tx(a, 0, "exchangeClaim", 0, 0, 0, 0, true); er == nil {
		t.Fatal("claim rollback missing")
	}
	won.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := tx(s, 0, "exchangeClaim", 0, 0, 0, 0, false)
			if err == nil {
				won.Add(1)
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatal("double claim", won.Load())
	}
	c := open()
	defer c.Close()
	_, er = c.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		sumA, sumB := int64(0), int64(0)
		for _, name := range names {
			sumA += Get(rs[name], Key(13005, 176075))
			sumB += Get(rs[name], Key(13005, 176076))
		}
		if sumA != 1 || sumB != 2 || Get(rs[names[0]], Key(13005, 176076)) != 1 {
			t.Fatal("escrow conservation", sumA, sumB)
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	if _, er = tx(c, 0, "exchangePublish", 176076, 176075, 0, 0, false); er != nil {
		t.Fatal(er)
	}
	now = now.Add(7 * 24 * time.Hour)
	v, er = tx(c, 0, "exchangeList", 0, 0, 0, 0, false)
	if er != nil || len(v.(map[string]any)["exchangeList"].([]ChaosExchangeOffer)) != 1 {
		t.Fatal("cross-period escrow lost", er)
	}
	if _, er = tx(c, 0, "exchangeCancel", 0, 0, 0, 0, false); er != nil {
		t.Fatal(er)
	}
	if _, er = tx(c, 0, "exchangeCancel", 0, 0, 0, 0, false); !IsRefusal(er) {
		t.Fatal("double escrow refund")
	}
}
