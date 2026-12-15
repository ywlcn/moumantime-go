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

func TestUnionAreaWarCitiesConcurrentReopen(t *testing.T) {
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
	world := fmt.Sprintf("territory-cities-%d-world", stamp)
	accounts := []string{}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i := 0; i < 3; i++ {
		acc := fmt.Sprintf("territory-cities-%d-%d", stamp, i)
		accounts = append(accounts, acc)
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(1061, 17)
			if i == 2 {
				r.Set(1061, 29)
			}
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(55099, 1), int64(100*(i+1)))
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		x, y, z := rs[accounts[0]], rs[accounts[1]], rs[accounts[2]]
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: x.ID, Members: map[int64]UnionMember{x.ID: {ID: x.ID, Account: x.Account}, y.ID: {ID: y.ID, Account: y.Account}}}, 72: {ID: 72, Leader: z.ID, Members: map[int64]UnionMember{z.ID: {ID: z.ID, Account: z.Account}}}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "union-area-war:city:17:71"
	args := gameconfig.Row{"activityId": 820, "unionId": 71}
	run := func(st *storage.Store, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			out, er := e.UnionAreaWarCities(rs[world], rs[accounts[0]], rs, "stronghold_detail", args)
			if er != nil {
				return er
			}
			if out.(map[string]any)["areaInfo"].(map[string]any)["hp"] != int64(3000) {
				return fmt.Errorf("city HP mismatch: %v", out)
			}
			out, er = e.UnionAreaWarCities(rs[world], rs[accounts[1]], rs, "defenders", args)
			if er != nil {
				return er
			}
			ds := out.(map[string]any)["defenderInfo"].([]UnionAreaWarDefender)
			if len(ds) != 2 || ds[0].MaxHP != 1000 || ds[1].MaxHP != 2000 {
				return fmt.Errorf("real roster mismatch: %v", ds)
			}
			if abort {
				return errors.New("abort city init")
			}
			return nil
		})
		return er
	}
	if run(a, true) == nil {
		t.Fatal("rollback absent")
	}
	r, err := b.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Data[key]) != 0 {
		t.Fatal("city rollback leaked")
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
			if er := run(st, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	saved, err := readPrivate[*UnionAreaWarCity](r, key)
	if err != nil || saved == nil || saved.CurHP != 3000 || len(saved.Defenders) != 2 {
		t.Fatalf("reopen initial city %v %v", saved, err)
	}
	period := saved.Period
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		// Controlled persisted-damage fixture: no battle handler is introduced.
		city, er := readPrivate[*UnionAreaWarCity](rs[world], key)
		if er != nil {
			return er
		}
		city.CurHP = 123
		city.Defenders[0].LeftHP = 0
		city.Defenders[1].LeftHP = 77
		if er = writePrivate(rs[world], key, city); er != nil {
			return er
		}
		rs[accounts[0]].Set(Key(55099, 1), 99999)
		out, er := e.UnionAreaWarCities(rs[world], rs[accounts[0]], rs, "stronghold_detail", args)
		if er != nil {
			return er
		}
		if out.(map[string]any)["areaInfo"].(map[string]any)["curHp"] != int64(123) {
			return errors.New("query healed city")
		}
		out, er = e.UnionAreaWarCities(rs[world], rs[accounts[1]], rs, "defenders", args)
		if er != nil {
			return er
		}
		ds := out.(map[string]any)["defenderInfo"].([]UnionAreaWarDefender)
		if ds[0].LeftHP != 0 || ds[1].LeftHP != 77 || ds[0].MaxHP != 1000 {
			return errors.New("query healed or rescaled roster")
		}
		for _, actor := range []*storage.Role{rs[accounts[0]], rs[accounts[2]]} {
			target := int64(72)
			if Get(actor, 1061) == 29 {
				target = 71
			}
			if _, er = e.UnionAreaWarCities(rs[world], actor, rs, "defenders", gameconfig.Row{"activityId": 820, "unionId": target}); !IsRefusal(er) {
				return errors.New("foreign city accepted")
			}
		}
		if _, er = e.UnionAreaWarCities(rs[world], rs[accounts[2]], rs, "stronghold_detail", gameconfig.Row{"activityId": 820, "unionId": 72}); er != nil {
			return er
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	d := open()
	defer d.Close()
	r, err = d.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	saved, err = readPrivate[*UnionAreaWarCity](r, key)
	if err != nil || saved.CurHP != 123 || saved.Defenders[0].LeftHP != 0 {
		t.Fatal("persisted damage lost", saved, err)
	}
	other, err := readPrivate[*UnionAreaWarCity](r, "union-area-war:city:29:72")
	if err != nil || other == nil || other.ServerID != 29 || other.HP != 3000 {
		t.Fatal("other realm city incorrect", other, err)
	}
	_, err = d.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		actor := rs[accounts[1]]
		delete(u.Guilds[71].Members, actor.ID)
		u.Guilds[73] = &UnionData{ID: 73, Leader: actor.ID, Members: map[int64]UnionMember{actor.ID: {ID: actor.ID, Account: actor.Account}}}
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, id := range []int64{71, 73} {
			if _, er = e.UnionAreaWarCities(rs[world], actor, rs, "defenders", gameconfig.Row{"activityId": 820, "unionId": id}); !IsRefusal(er) {
				return errors.New("changed union inherited city")
			}
		}
		rs[accounts[0]].Set(Key(2004, 1022), 0)
		if _, er = e.UnionAreaWarCities(rs[world], rs[accounts[0]], rs, "defenders", args); !IsRefusal(er) {
			return errors.New("locked actor accepted")
		}
		rs[accounts[0]].Set(Key(2004, 1022), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(period+7*86400+12*3600, 0)
	_, err = d.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.UnionAreaWarCities(rs[world], rs[accounts[0]], rs, "defenders", args); !IsRefusal(er) {
			return errors.New("signup city accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(period+7*86400+30*3600, 0)
	_, err = d.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		out, er := e.UnionAreaWarCities(rs[world], rs[accounts[0]], rs, "defenders", args)
		if er != nil {
			return er
		}
		ds := out.(map[string]any)["defenderInfo"].([]UnionAreaWarDefender)
		if len(ds) != 1 || ds[0].LeftHP != 999990 {
			return fmt.Errorf("new period not rebuilt: %v", ds)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
