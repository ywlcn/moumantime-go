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

func TestWarPersonalVisitRegisteredConcurrent(t *testing.T) {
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
	slots := list.Response.Data.(map[string]any)["slotMsgList"].([]*gameplay.WarPersonalSlot)
	if len(slots) != 5 || slots[0].Event != 20101 {
		t.Fatalf("slots %+v", slots)
	}
	first, _ := a.LoadOrCreate(account, makers[account])
	before := gameplay.Get(first, gameplay.Key(13005, 100000))
	energy := gameplay.Get(first, gameplay.Key(13005, 101040))
	levelAwardBefore := gameplay.Get(first, gameplay.Key(13005, 110171))
	if gameplay.Get(first, 22043) != 1 {
		t.Fatal("level bootstrap missing")
	}
	for _, id := range []int64{1, 3} {
		res := call(ra, "warGrab", "dispatch", map[string]any{"soldierType": 0, "id": id, "cityTid": gameplay.Get(first, 21041), "fightType": 201, "pathList": []any{}})
		if res.Response.Code != nil {
			t.Fatal(res.Response)
		}
	}
	settle := func(reg *message.Registry, ids ...int64) message.Result {
		values := []any{}
		for _, id := range ids {
			values = append(values, id)
		}
		return call(reg, "warGrab", "eventSettle", map[string]any{"posTidList": values})
	}
	if settle(ra, 1).Response.Code == nil {
		t.Fatal("early visit granted")
	}
	now = now.Add(5 * time.Second)
	if res := call(rb, "war", "ping", map[string]any{"cityList": []any{}}); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	drainSession := session()
	finishCount := 0
	for _, p := range rb.DrainPushes(drainSession) {
		if p.OpCode == 800900552 {
			finishCount++
			save("finishNotice", p)
		}
		if p.OpCode == 800900550 {
			save("finished", p)
		}
	}
	if finishCount != 2 {
		t.Fatalf("finish notifications %d", finishCount)
	}
	call(rb, "war", "ping", map[string]any{"cityList": []any{}})
	for _, p := range rb.DrainPushes(drainSession) {
		if p.OpCode == 800900552 {
			t.Fatal("finish notice replay")
		}
	}
	if settle(ra, 1, 9).Response.Code == nil {
		t.Fatal("mixed invalid batch accepted")
	}
	after, _ := a.LoadOrCreate(account, makers[account])
	if gameplay.Get(after, gameplay.Key(13005, 100000)) != before || gameplay.Get(after, gameplay.Key(13005, 101040)) != energy {
		t.Fatal("batch rollback or zero-cost visit failed")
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
			if result := settle(reg, 1); result.Response.Code == nil {
				save("settled", result.Response)
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	fresh, _ := a.LoadOrCreate(account, makers[account])
	stale := &gameplay.WarPersonalFinishPush{Account: account, Slot: 1}
	opcode, _, er := stale.Refresh(fresh)
	if er != nil || opcode != 0 {
		t.Fatal("claimed finish notification revived")
	}
	if wins.Load() != 1 {
		t.Fatalf("wins %d", wins.Load())
	}
	// Queued pre-claim notifications must refresh to current slots, never resurrect slot1.
	for _, p := range ra.DrainPushes(session()) {
		if p.OpCode == 800900550 {
			for _, v := range p.Data.([]*gameplay.WarPersonalSlot) {
				if v.ID == 1 {
					t.Fatal("stale notification resurrected claimed slot")
				}
			}
		}
	}
	c := open()
	defer c.Close()
	if settle(mk(c), 3).Response.Code != nil {
		t.Fatal("reopened ready event failed")
	}
	if settle(rb, 1).Response.Code == nil {
		t.Fatal("duplicate claim accepted")
	}
	after, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(after, gameplay.Key(13005, 100000))-before != 1600 || gameplay.Get(after, 17043) != 0 || gameplay.Get(after, 22043) != 2 || gameplay.Get(after, gameplay.Key(13005, 110171))-levelAwardBefore != gameconfig.Number(cfg.Get("GrabLv", 2).A("award_count")[0]) {
		t.Fatalf("actual configured reward/counter mismatch resource=%d count=%d lv=%d award=%d expected=%d", gameplay.Get(after, gameplay.Key(13005, 100000))-before, gameplay.Get(after, 17043), gameplay.Get(after, 22043), gameplay.Get(after, gameplay.Key(13005, 110171))-levelAwardBefore, gameconfig.Number(cfg.Get("GrabLv", 2).A("award_count")[0]))
	}
	list = call(ra, "warGrab", "getEventList", nil)
	if len(list.Response.Data.(map[string]any)["slotMsgList"].([]*gameplay.WarPersonalSlot)) != 3 {
		t.Fatal("same-window infinite refresh")
	}
	now = now.Add(8 * time.Hour)
	list = call(rb, "warGrab", "getEventList", nil)
	if len(list.Response.Data.(map[string]any)["slotMsgList"].([]*gameplay.WarPersonalSlot)) != 5 {
		t.Fatal("next configured refresh missing")
	}
	if path := os.Getenv("WAR_PERSONAL_FIXTURE"); path != "" {
		raw, _ := json.Marshal(wires)
		if er := os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
