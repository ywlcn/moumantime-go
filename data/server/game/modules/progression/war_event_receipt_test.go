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

func TestWarEventReceiptRegisteredConcurrent(t *testing.T) {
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
		m.registerWarLeader(reg, world)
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
	settle := func(reg *message.Registry, ids ...any) message.Result {
		if ids == nil {
			ids = []any{}
		}
		return call(reg, "warGrab", "eventSettle", map[string]any{"posTidList": ids})
	}
	if settle(ra).Response.Code == nil {
		t.Fatal("empty fake success")
	}
	if call(ra, "warGrab", "fightLeader", map[string]any{"soldierType": 1, "pathList": []any{home}}).Response.Code != nil {
		t.Fatal("dispatch")
	}
	now = now.Add(13 * time.Second)
	if call(rb, "war", "ping", map[string]any{"cityList": []any{}}).Response.Code != nil {
		t.Fatal("ping")
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	before := gameplay.Get(first, gameplay.Key(13005, 110130))
	if gameplay.Get(first, 18043) != 1 || before != 1 {
		t.Fatal("producer missing")
	}
	// Failed explicit batch must leave presentation receipt and assets untouched.
	if settle(ra, int64(9)).Response.Code == nil {
		t.Fatal("invalid explicit")
	}
	const marker = "receipt forced rollback"
	_, rollbackErr := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.WarPersonalCommand(rs[account], "personal-settle", gameconfig.Row{"posTidList": []any{}}); er != nil {
			return er
		}
		return fmt.Errorf(marker)
	})
	if rollbackErr == nil || rollbackErr.Error() != marker {
		t.Fatal("rollback not exercised", rollbackErr)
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
			res := settle(reg)
			if res.Response.Code == nil {
				wins.Add(1)
				save("receipt", res.Response)
				events := res.Response.Data.(map[string]any)["eventList"].([]any)
				if len(events) != 1 || events[0].(map[string]any)["eventType"] != int64(2) {
					t.Error("receipt payload", events)
				}
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("receipt claims", wins.Load())
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 110130)) != before || gameplay.Get(first, 18043) != 1 {
		t.Fatal("second grant")
	}
	c := open()
	defer c.Close()
	if settle(mk(c)).Response.Code == nil {
		t.Fatal("reopened replay")
	}
	// Explicit personal claim cannot drain the pending field receipt.
	if call(ra, "warGrab", "fightLeader", map[string]any{"soldierType": 1, "pathList": []any{home}}).Response.Code != nil {
		t.Fatal("second dispatch")
	}
	call(ra, "warGrab", "getEventList", nil)
	if call(ra, "warGrab", "dispatch", map[string]any{"soldierType": 0, "id": 1, "cityTid": home, "fightType": 201, "pathList": []any{}}).Response.Code != nil {
		t.Fatal("visit dispatch")
	}
	now = now.Add(13 * time.Second)
	call(rb, "war", "ping", map[string]any{"cityList": []any{}})
	if settle(ra, int64(1), int64(9)).Response.Code == nil {
		t.Fatal("mixed batch")
	}
	if settle(rb, int64(1)).Response.Code != nil {
		t.Fatal("explicit personal claim")
	}
	res := settle(ra)
	if res.Response.Code != nil {
		t.Fatal("explicit drained receipt")
	}
	save("secondReceipt", res.Response)
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 110130)) != before+1 {
		t.Fatal("second receipt duplicated award")
	}
	// Original default [] also settles completed private visits, without receipts.
	if call(ra, "warGrab", "dispatch", map[string]any{"soldierType": 0, "id": 3, "cityTid": home, "fightType": 201, "pathList": []any{}}).Response.Code != nil {
		t.Fatal("automatic visit dispatch")
	}
	now = now.Add(13 * time.Second)
	res = settle(rb)
	if res.Response.Code != nil {
		t.Fatal("automatic visit settlement")
	}
	save("automaticVisit", res.Response)
	if settle(ra).Response.Code == nil {
		t.Fatal("automatic visit replay")
	}
	// Computed failed battle still has a real presentation receipt, with no award.
	account = members[1]
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[account].Set(gameplay.Key(90041, 1), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call(ra, "war", "enter", nil)
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	if call(ra, "warGrab", "fightLeader", map[string]any{"soldierType": 1, "pathList": []any{home}}).Response.Code != nil {
		t.Fatal("failure dispatch")
	}
	now = now.Add(30 * time.Second)
	call(rb, "war", "ping", map[string]any{"cityList": []any{}})
	res = settle(ra)
	if res.Response.Code != nil {
		t.Fatal("loss receipt")
	}
	save("lostReceipt", res.Response)
	events := res.Response.Data.(map[string]any)["eventList"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["win"] != false {
		t.Fatal("loss invented win")
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 110130)) != 0 || gameplay.Get(first, 18043) != 0 {
		t.Fatal("loss grant")
	}
	if p := os.Getenv("WAR_EVENT_RECEIPT_FIXTURE"); p != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
