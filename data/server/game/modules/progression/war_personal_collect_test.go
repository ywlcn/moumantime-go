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

func TestWarPersonalCollectRegisteredConcurrent(t *testing.T) {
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

	list := call(ra, "warGrab", "getEventList", nil)
	if list.Response.Code != nil {
		t.Fatal(list.Response)
	}
	save("list", list.Response)
	first, _ := a.LoadOrCreate(account, makers[account])
	home := gameplay.Get(first, 21041)
	before := gameplay.Get(first, gameplay.Key(13005, 100002))
	dispatch := func(reg *message.Registry) message.Result {
		return call(reg, "warGrab", "dispatch", map[string]any{"soldierType": 1, "id": 5, "cityTid": home, "fightType": 203, "pathList": []any{home}})
	}
	if r := dispatch(ra); r.Response.Code != nil {
		t.Fatal(r.Response)
	}
	if r := dispatch(rb); r.Response.Code == nil {
		t.Fatal("duplicate dispatch")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[account]
		var all map[int64]*gameplay.WarPersonalCollector
		if er := json.Unmarshal(r.Data["war:personal-collect"], &all); er != nil {
			return er
		}
		all[1].Soldier = 0
		all[1].Power = 0
		raw, _ := json.Marshal(all)
		r.Data["war:personal-collect"] = raw
		var st gameplay.WarPersonalState
		if er := json.Unmarshal(r.Data["war:personal"], &st); er != nil {
			return er
		}
		st.Slots[5].CollectTotalCount = 0
		raw, _ = json.Marshal(st)
		r.Data["war:personal"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	movingRole, _ := a.LoadOrCreate(account, makers[account])
	movingSlots, _ := gameplay.WarPersonalSlots(movingRole)
	save("moving", movingSlots)
	settle := func(reg *message.Registry) message.Result {
		return call(reg, "warGrab", "eventSettle", map[string]any{"posTidList": []any{5}})
	}
	if settle(ra).Response.Code == nil {
		t.Fatal("early collection")
	}
	now = now.Add(5 * time.Second)
	ping := func() {
		r := call(rb, "war", "ping", map[string]any{"cityList": []any{}})
		if r.Response.Code != nil {
			t.Fatal(r.Response)
		}
	}
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 9 {
		t.Fatal("not collecting")
	}
	slots, _ := gameplay.WarPersonalSlots(first)
	for _, v := range slots {
		if v.ID == 5 && v.End-v.Start != 5750 {
			t.Fatalf("duration %d", v.End-v.Start)
		}
	}
	save("collecting", slots)
	teamView, _ := gameplay.WarPersonalCollectSnapshot(first)
	save("teams", teamView)
	now = now.Add(5750 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 2 {
		t.Fatal("not returning")
	}
	finishCount := 0
	for _, p := range rb.DrainPushes(session()) {
		if p.OpCode == 800900552 {
			finishCount++
			save("finishNotice", p)
		}
	}
	if finishCount != 1 {
		t.Fatalf("collect notices %d", finishCount)
	}
	var wg sync.WaitGroup
	var successes atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			r := settle(reg)
			if r.Response.Code == nil {
				successes.Add(1)
				save("settled", r.Response)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("claim successes %d", successes.Load())
	}
	c := open()
	defer c.Close()
	if settle(mk(c)).Response.Code == nil {
		t.Fatal("duplicate after reopen")
	}
	first, _ = c.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 100002))-before != 23000000 {
		t.Fatal("actual collected amount mismatch")
	}
	if gameplay.Get(first, gameplay.Key(90041, 1)) != 100 {
		t.Fatal("collection altered soldiers")
	}
	now = now.Add(5 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	teams, _ := gameplay.WarPersonalCollectSnapshot(first)
	if len(teams) != 0 || gameplay.Get(first, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("return did not finish")
	}

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[account]
		var all map[int64]*gameplay.WarPersonalCollector
		if er := json.Unmarshal(r.Data["war:personal-collect"], &all); er != nil {
			return er
		}
		all[1].Soldier = 0
		all[1].Power = 0
		raw, _ := json.Marshal(all)
		r.Data["war:personal-collect"] = raw
		r.Set(gameplay.Key(2021, 1), 0)
		r.Set(gameplay.Key(90041, 1), 0)
		return e.WarPersonalCollectSync(r)
	})
	if err != nil {
		t.Fatal("inactive legacy collector must not project empty current army", err)
	}
	// A one-soldier collection is capped by the original 6000-second limit;
	// offline advancement collects only actual capacity, without troop losses.
	account = members[1]
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[account].Set(gameplay.Key(90041, 1), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if res := call(ra, "warGrab", "getEventList", nil); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	before = gameplay.Get(first, gameplay.Key(13005, 100002))
	if res := dispatch(ra); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	now = now.Add(6010 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("offline collection return")
	}
	bad := call(ra, "warGrab", "eventSettle", map[string]any{"posTidList": []any{5, 9}})
	if bad.Response.Code == nil {
		t.Fatal("mixed collection accepted")
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 100002)) != before {
		t.Fatal("mixed collection rollback")
	}
	if res := settle(rb); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 100002))-before != 240000 {
		t.Fatal("capped collection amount")
	}
	account = members[2]
	if res := call(ra, "warGrab", "getEventList", nil); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	if res := dispatch(ra); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	now = now.Add(7 * 24 * time.Hour)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	teams, _ = gameplay.WarPersonalCollectSnapshot(first)
	if len(teams) != 0 || gameplay.Get(first, gameplay.Key(90041, 1)) != 100 {
		t.Fatal("old round collector survived")
	}
	if settle(rb).Response.Code == nil {
		t.Fatal("old round collection granted")
	}
	if path := os.Getenv("WAR_COLLECT_FIXTURE"); path != "" {
		raw, _ := json.Marshal(wires)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
