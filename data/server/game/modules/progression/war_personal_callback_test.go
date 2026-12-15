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

func TestWarPersonalCallbackRegisteredConcurrent(t *testing.T) {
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
			r.Set(gameplay.Key(90041, 1), 100)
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

	call(ra, "warGrab", "getEventList", nil)
	first, _ := a.LoadOrCreate(account, makers[account])
	home := gameplay.Get(first, 21041)
	dispatch := func(typ, id int64) {
		res := call(ra, "warGrab", "dispatch", map[string]any{"soldierType": 1, "id": id, "cityTid": home, "fightType": typ, "pathList": []any{home}})
		if res.Response.Code != nil {
			t.Fatal(res.Response)
		}
	}
	callback := func(reg *message.Registry, typ int64) message.Result {
		return call(reg, "warGrab", "callBack", map[string]any{"soldierType": 1, "fightType": typ})
	}
	ping := func() {
		r := call(rb, "war", "ping", map[string]any{"cityList": []any{}})
		if r.Response.Code != nil {
			t.Fatal(r.Response)
		}
	}
	dispatch(202, 2)
	now = now.Add(2 * time.Second)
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
			r := callback(reg, 202)
			if r.Response.Code == nil {
				wins.Add(1)
				save("callback", r.Response)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("callback count %d", wins.Load())
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	teams, err := e.WarMovementTeams(first)
	if err != nil {
		t.Fatal(err)
	}
	if len(teams) != 1 {
		t.Fatalf("return teams %v", teams)
	}
	m := teams[0].(map[string]any)
	if m["state"] != int64(2) || m["target"] != home || m["endTime"].(int64)-now.Unix() != 2 {
		t.Fatal("in-transit return interval", m)
	}
	now = now.Add(2 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(90041, 1)) != 100 || gameplay.Get(first, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("callback changed soldiers")
	}
	slots, _ := gameplay.WarPersonalSlots(first)
	for _, v := range slots {
		if v.ID == 2 && (v.Start != 0 || v.Finish) {
			t.Fatal("cancelled battle cannot retry")
		}
	}
	dispatch(203, 5)
	if v := call(ra, "warGrab", "dispatch", map[string]any{"soldierType": 0, "id": 1, "cityTid": home, "fightType": 201, "pathList": []any{}}); v.Response.Code != nil {
		t.Fatal(v.Response)
	}
	now = now.Add(15 * time.Second)
	first, _ = a.LoadOrCreate(account, makers[account])
	before := gameplay.Get(first, gameplay.Key(13005, 100002))
	if res := callback(rb, 203); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	slots, _ = gameplay.WarPersonalSlots(first)
	save("slots", slots)
	notices := 0
	for _, p := range rb.DrainPushes(session()) {
		if p.OpCode == 800900552 {
			notices++
			if p.Data.(*gameplay.WarPersonalSlot).ID != 1 {
				t.Fatal("callback duplicated collect result")
			}
		}
	}
	if notices != 1 {
		t.Fatal("callback suppressed unrelated visit finish", notices)
	}
	for _, v := range slots {
		if v.ID == 5 && (!v.Finish || v.Collected != 40000) {
			t.Fatalf("partial resources %+v", v)
		}
	}
	c := open()
	defer c.Close()
	if callback(mk(c), 203).Response.Code == nil {
		t.Fatal("reopened callback replay")
	}
	claim := call(ra, "warGrab", "eventSettle", map[string]any{"posTidList": []any{5}})
	if claim.Response.Code != nil {
		t.Fatal(claim.Response)
	}
	save("settled", claim.Response)
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 100002))-before != 40000 {
		t.Fatal("partial claim mismatch")
	}
	now = now.Add(5 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("collector callback return")
	}
	if path := os.Getenv("WAR_CALLBACK_FIXTURE"); path != "" {
		raw, _ := json.Marshal(wires)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
