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

func TestUnionAreaWarSceneConcurrentReopen(t *testing.T) {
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
	world := fmt.Sprintf("territory-scene-%d-world", stamp)
	accounts := []string{}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i := 0; i < 7; i++ {
		acc := fmt.Sprintf("territory-scene-%d-%d", stamp, i)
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
			id := int64(1071 + i)
			u.Guilds[id] = &UnionData{ID: id, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: acc}}}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	p, _, _ := e.activityPeriod()
	now = time.Unix(p+49*3600, 0)
	args := gameconfig.Row{"activityId": 820, "defendUnionId": 1072, "dataType": 0, "currentDefender": 0}
	var last any
	query := func(st *storage.Store, acc, op string, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			last, x = e.UnionAreaWarScene(rs[world], rs[acc], rs, op, args)
			if x != nil {
				return x
			}
			if abort {
				return errors.New("forced scene abort")
			}
			return nil
		})
		return er
	}
	if query(a, accounts[0], "call", true) == nil {
		t.Fatal("missing rollback")
	}
	r, err := b.LoadOrCreate(accounts[0], makers[accounts[0]])
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Data["union-area-war:scene"]) != 0 {
		t.Fatal("selection rollback leaked")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 != 0 {
				st = b
			}
			_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, x := e.UnionAreaWarScene(rs[world], rs[accounts[0]], rs, "call", args)
				return x
			})
			if er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	if err = query(c, accounts[0], "fight_scene", false); err != nil {
		t.Fatal(err)
	}
	scene := last.(map[string]any)["sceneData"].(map[string]any)
	def := scene["defenderInfo"].(*UnionAreaWarDefender)
	if def.RoleID != stamp/1000+1 {
		t.Fatalf("wrong defender %+v", def)
	}
	if err = query(c, accounts[1], "call", false); !IsRefusal(err) {
		t.Fatal("self target accepted", err)
	}
	if err = query(c, accounts[6], "call", false); !IsRefusal(err) {
		t.Fatal("foreign server accepted", err)
	}
	if err = query(c, accounts[0], "attack", false); !IsRefusal(err) {
		t.Fatal("unimplemented attack accepted", err)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		city, er := readPrivate[*UnionAreaWarCity](rs[world], "union-area-war:city:17:1072")
		if er != nil {
			return er
		}
		city.Defenders[0].LeftHP = 0
		city.CurHP = 0
		return writePrivate(rs[world], "union-area-war:city:17:1072", city)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = query(c, accounts[0], "call", false); !IsRefusal(err) {
		t.Fatal("destroyed city called", err)
	}
	if err = query(c, accounts[0], "fight_scene", false); err != nil {
		t.Fatal(err)
	}
	scene = last.(map[string]any)["sceneData"].(map[string]any)
	if _, ok := scene["defenderInfo"]; ok {
		t.Fatal("dead selection survived")
	}
	now = time.Unix(p+50*3600, 0)
	if err = query(c, accounts[0], "fight_scene", false); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(p+64*3600, 0)
	if err = query(c, accounts[0], "fight_scene", false); !IsRefusal(err) {
		t.Fatal("prepare scene accepted", err)
	}
	now = time.Unix(p+89*3600, 0)
	args["defendUnionId"] = 1073
	if err = query(c, accounts[0], "call", false); err != nil {
		t.Fatal(err)
	}
	beforeDay := last.(map[string]any)["defenderInfo"].(*UnionAreaWarDefender).RoleID
	now = time.Unix(p+97*3600, 0)
	if err = query(c, accounts[0], "fight_scene", false); err != nil {
		t.Fatal(err)
	}
	if last.(map[string]any)["sceneData"].(map[string]any)["defenderInfo"].(*UnionAreaWarDefender).RoleID != beforeDay {
		t.Fatal("day reset selection")
	}
	now = time.Unix(p+129*3600, 0)
	args["defendUnionId"] = 1076
	if err = query(c, accounts[0], "call", false); !IsRefusal(err) {
		t.Fatal("eliminated final target accepted", err)
	}
	args["defendUnionId"] = 1072
	now = time.Unix(p+7*86400+49*3600, 0)
	if err = query(c, accounts[0], "call", false); err != nil {
		t.Fatal(err)
	}
	t.Log("dual Store 12 calls, abort, third Store reopen, destroyed/dead cleanup, day/week/server/self/phase isolation passed")
}
