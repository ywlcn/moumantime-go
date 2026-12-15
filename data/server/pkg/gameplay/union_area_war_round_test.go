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

func TestUnionAreaWarRoundConcurrentReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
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
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("territory-round-%d-world", stamp)
	accounts := []string{}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i := 0; i < 7; i++ {
		acc := fmt.Sprintf("territory-round-%d-%d", stamp, i)
		accounts = append(accounts, acc)
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(5001, 1)
			r.Set(Key(13005, 101000), 10000)
			r.Set(1061, 17)
			if i == 6 {
				r.Set(1061, 29)
			}
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(55099, 1), int64(100*(i+1)))
			return r
		}
	}

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for i, acc := range accounts {
			r := rs[acc]
			id := int64(71 + i)
			u.Guilds[id] = &UnionData{ID: id, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: acc}}}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	p, _, _ := e.activityPeriod()
	for i, acc := range accounts {
		for n := 0; n <= i; n++ {
			_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, er := e.UnionAreaWarBuild(rs[world], rs[acc], rs, 820, []UnionAreaWarBuildParam{{2, 1, 50, 101}})
				return er
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		c, er := readPrivate[*UnionAreaWarCity](rs[world], "union-area-war:city:17:71")
		if er != nil {
			return er
		}
		c.CurHP = 123
		c.Defenders[0].LeftHP = 0
		return writePrivate(rs[world], "union-area-war:city:17:71", c)
	})
	if err != nil {
		t.Fatal(err)
	}
	query := func(st *storage.Store, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.UnionAreaWarCities(rs[world], rs[accounts[0]], rs, "stronghold_detail", gameconfig.Row{"activityId": 820, "unionId": 71})
			if er != nil {
				return er
			}
			if abort {
				return errors.New("forced round abort")
			}
			return nil
		})
		return er
	}
	now = time.Unix(p+48*3600, 0)
	if query(a, true) == nil {
		t.Fatal("missing rollback")
	}
	r, err := b.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Data["union-area-war:rounds:17"]) != 0 {
		t.Fatal("round rollback leaked")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := query(st, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	inspect := func(st *storage.Store, stage int64) {
		t.Helper()
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			rounds, re := readPrivate[*UnionAreaWarRounds](rs[world], "union-area-war:rounds:17")
			if re != nil {
				return re
			}
			if rounds == nil || !rounds.Locked[1] || len(rounds.Results[1]) != 6 {
				return fmt.Errorf("round lock %v", rounds)
			}
			c, re := readPrivate[*UnionAreaWarCity](rs[world], "union-area-war:city:17:71")
			if re != nil {
				return re
			}
			high, re := readPrivate[*UnionAreaWarCity](rs[world], "union-area-war:city:17:76")
			if re != nil {
				return re
			}
			if high.HP != 6600 {
				return fmt.Errorf("level2 10 percent HP mismatch: %d", high.HP)
			}
			if c.CurHP != 123 || c.Defenders[0].LeftHP != 0 {
				return errors.New("phase query healed")
			}
			if stage >= 2 && !rounds.Settled[1] {
				return errors.New("first settlement missing")
			}
			if stage >= 3 {
				if !rounds.Settled[2] {
					return errors.New("final roster missing")
				}
				for i := 0; i < 6; i++ {
					city, re := readPrivate[*UnionAreaWarCity](rs[world], fmt.Sprintf("union-area-war:city:17:%d", 71+i))
					if re != nil {
						return re
					}
					if city.Up != (i >= 2) {
						return fmt.Errorf("finalist %d %v", i, city.Up)
					}
				}
			}
			if stage == 4 {
				if !rounds.Settled[3] || len(rounds.Results[3]) != 4 || rounds.Results[3][0].Union != 76 {
					return fmt.Errorf("final result %v", rounds.Results[3])
				}
			}
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	inspect(b, 1)
	now = time.Unix(p+64*3600, 0)
	if er := query(b, false); er != nil {
		t.Fatal(er)
	}
	inspect(b, 2)
	now = time.Unix(p+104*3600, 0)
	if er := query(a, false); er != nil {
		t.Fatal(er)
	}
	inspect(a, 3)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.UnionAreaWarBuild(rs[world], rs[accounts[0]], rs, 820, []UnionAreaWarBuildParam{{2, 1, 50, 101}})
		return er
	})
	if !IsRefusal(err) {
		t.Fatal("eliminated build", err)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.UnionAreaWarBuild(rs[world], rs[accounts[5]], rs, 820, []UnionAreaWarBuildParam{{2, 1, 50, 101}})
		return er
	})
	if err != nil {
		t.Fatal("finalist prepare build", err)
	}
	now = time.Unix(p+129*3600, 0)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.UnionAreaWarBuild(rs[world], rs[accounts[5]], rs, 820, []UnionAreaWarBuildParam{{2, 1, 50, 101}})
		return er
	})
	if !IsRefusal(err) {
		t.Fatal("final fight build", err)
	}
	now = time.Unix(p+144*3600, 0)
	if er := query(b, false); er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	inspect(c, 4)
	before, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	raw := string(before.Data["union-area-war:rounds:17"])
	if er := query(c, false); er != nil {
		t.Fatal(er)
	}
	after, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	if string(after.Data["union-area-war:rounds:17"]) != raw {
		t.Fatal("settlement repeated")
	}
	actor, err := c.LoadOrCreate(accounts[0], makers[accounts[0]])
	if err != nil {
		t.Fatal(err)
	}
	detail, err := e.ActivityDetail(actor, 820)
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := json.Marshal(detail)
	if len(blob) < 1000 {
		t.Fatal("empty detail")
	}
}
