package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWarFieldSoldierRegisteredConcurrent(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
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
	prefix := fmt.Sprintf("war-clock-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	opened := map[string]int64{}
	for i := 0; i < 5; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
		opened[acc] = now.Unix() - int64(i)*2*86400
	}
	roles, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range members {
			r := rs[acc]
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: now.Unix()}
			r.Set(1052, 1)
			r.Set(gameplay.Key(2021, 1), 101)
			r.Set(gameplay.Key(90041, 1), 50000)
			r.Set(gameplay.Key(13005, 101040), 100)
			r.Set(3061, opened[acc])
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		raw, _ := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerWarMass(reg, world)
		m.registerWarPersonal(reg, world)
		m.registerWarPersonalCallback(reg, world)
		reg.DrainPushes = m.Context.Drain
		return reg
	}
	ra, rb := mk(a), mk(b)
	wires := map[string]string{}
	var wireMu sync.Mutex
	save := func(k string, v any) {
		raw, er := msgpack.Marshal(v)
		if er != nil {
			t.Error(er)
			return
		}
		wireMu.Lock()
		wires[k] = base64.StdEncoding.EncodeToString(raw)
		wireMu.Unlock()
	}
	account := members[0]
	session := func() *message.Session {
		return &message.Session{Account: account, RoleID: roles[account].ID, Authenticated: true}
	}
	call := func(reg *message.Registry, module, op string, data any) message.Result {
		out, er := reg.Dispatch(session(), proto.Request{Sequence: 1, Module: module, Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}

	call(ra, "war", "enter", nil)
	first, _ := a.LoadOrCreate(account, makers[account])
	home := gameplay.Get(first, 21041)
	before := gameplay.Get(first, gameplay.Key(13005, 101000))
	beforeScroll := gameplay.Get(first, gameplay.Key(13005, 110022))
	dispatch := func(reg *message.Registry, id int64) message.Result {
		return call(reg, "warGrab", "dispatch", map[string]any{"soldierType": 1, "id": id, "cityTid": home, "fightType": 3, "pathList": []any{home}})
	}
	if dispatch(ra, home*100+3).Response.Code == nil {
		t.Fatal("skipped public level")
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			if dispatch(reg, home*100).Response.Code == nil {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("public dispatch duplicate", wins.Load())
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 101040)) != 80 {
		t.Fatal("public cost mismatch")
	}
	ping := func(reg *message.Registry) {
		res := call(reg, "war", "ping", map[string]any{"cityList": []any{}})
		if res.Response.Code != nil {
			t.Error(res.Response)
		}
	}
	now = now.Add(8 * time.Second)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			ping(reg)
		}(i)
	}
	wg.Wait()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, 19043) != 1 || gameplay.Get(first, gameplay.Key(90041, 1)) != 49000 {
		t.Fatalf("public result lv=%d troops=%d", gameplay.Get(first, 19043), gameplay.Get(first, gameplay.Key(90041, 1)))
	}
	if gameplay.Get(first, gameplay.Key(13005, 101000))-before != 100 || gameplay.Get(first, gameplay.Key(13005, 110022))-beforeScroll != 200 {
		t.Fatal("public first award")
	}
	for _, reg := range []*message.Registry{ra, rb} {
		for _, p := range reg.DrainPushes(session()) {
			if p.OpCode == 80090108 {
				save("fightPush", p)
			}
		}
	}
	now = now.Add(5 * time.Second)
	ping(rb)
	if dispatch(rb, home*100).Response.Code != nil {
		t.Fatal("repeat public fight")
	}
	now = now.Add(13 * time.Second)
	ping(ra)
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 101000))-before != 100 || gameplay.Get(first, gameplay.Key(13005, 110022))-beforeScroll != 300 {
		t.Fatal("first clear duplicated or repeat base missing")
	}
	c := open()
	defer c.Close()
	ping(mk(c))
	first, _ = c.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 110022))-beforeScroll != 300 {
		t.Fatal("reopened public reward replay")
	}
	account = members[1]
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[account].Set(gameplay.Key(90041, 1), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call(ra, "war", "enter", nil)
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	if dispatch(ra, home*100).Response.Code != nil {
		t.Fatal("losing dispatch")
	}
	now = now.Add(30 * time.Second)
	ping(rb)
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, 19043) != 0 || gameplay.Get(first, gameplay.Key(90041, 1)) != 0 || gameplay.Get(first, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("losing public battle")
	}
	for _, p := range rb.DrainPushes(session()) {
		if p.OpCode == 80090108 {
			save("lostFightPush", p)
		}
	}

	account = members[2]
	call(ra, "war", "enter", nil)
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	if dispatch(ra, home*100).Response.Code != nil {
		t.Fatal("cross round dispatch")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[account].Set(gameplay.Key(90041, 1), 777); return nil })
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	ping(rb)
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, 19043) != 0 || gameplay.Get(first, gameplay.Key(90041, 1)) != 777 {
		t.Fatal("old public army overwrote new round")
	}
	teams, _ := gameplay.WarFieldTeams(first)
	if len(teams) != 0 {
		t.Fatal("old public army retained")
	}

	account = members[3]
	call(ra, "war", "enter", nil)
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	if dispatch(ra, home*100).Response.Code != nil {
		t.Fatal("callback public dispatch")
	}
	now = now.Add(2 * time.Second)
	res := call(rb, "warGrab", "callBack", map[string]any{"fightType": 3, "soldierType": 1})
	if res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	now = now.Add(2 * time.Second)
	ping(ra)
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 0 || gameplay.Get(first, gameplay.Key(90041, 1)) != 50000 || gameplay.Get(first, 19043) != 0 {
		t.Fatal("public callback return/reward mismatch")
	}
	if path := os.Getenv("WAR_FIELD_FIXTURE"); path != "" {
		raw, _ := json.Marshal(wires)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
