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

func TestWarPersonalBattleRegisteredConcurrent(t *testing.T) {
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
	dispatch := func(reg *message.Registry) message.Result {
		return call(reg, "warGrab", "dispatch", map[string]any{"soldierType": 1, "id": 2, "cityTid": home, "fightType": 202, "pathList": []any{home}})
	}
	settle := func(reg *message.Registry, ids ...int64) message.Result {
		vals := []any{}
		for _, id := range ids {
			vals = append(vals, id)
		}
		return call(reg, "warGrab", "eventSettle", map[string]any{"posTidList": vals})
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
			r := dispatch(reg)
			if r.Response.Code == nil {
				successes.Add(1)
				save("dispatch", r.Response)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("dispatch successes %d", successes.Load())
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(13005, 101040)) != 90 {
		t.Fatal("dispatch cost duplicated")
	}
	if settle(ra, 2).Response.Code == nil {
		t.Fatal("early battle claim")
	}
	ping := func() {
		res := call(rb, "war", "ping", map[string]any{"cityList": []any{}})
		if res.Response.Code != nil {
			t.Fatal(res.Response)
		}
	}
	now = now.Add(5 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 5 {
		t.Fatal("arrival not fighting")
	}
	now = now.Add(3 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 2 {
		t.Fatal("finished not returning")
	}
	slots, _ := gameplay.WarPersonalSlots(first)
	var result *gameplay.WarPersonalBattleResult
	for _, slot := range slots {
		if slot.ID == 2 {
			result = slot.Battle
		}
	}
	if result == nil || !result.Win || result.Own.Die != 500 || result.Own.Left != 49500 {
		t.Fatalf("computed battle %+v", result)
	}
	teams, _ := gameplay.WarPersonalArmySnapshot(first)
	save("teams", teams)
	drainSession := session()
	resultCount := 0
	for _, p := range rb.DrainPushes(drainSession) {
		if p.OpCode == 80090108 {
			resultCount++
			save("fightPush", p)
		}
	}
	if resultCount != 1 {
		t.Fatal("missing actual fight result", resultCount)
	}
	ping()
	for _, p := range rb.DrainPushes(drainSession) {
		if p.OpCode == 80090108 {
			t.Fatal("replayed battle result")
		}
	}
	if settle(ra, 2, 9).Response.Code == nil {
		t.Fatal("mixed invalid claim")
	}
	successes.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			res := settle(reg, 2)
			if res.Response.Code == nil {
				successes.Add(1)
				save("settled", res.Response)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("claim successes %d", successes.Load())
	}
	c := open()
	defer c.Close()
	if settle(mk(c), 2).Response.Code == nil {
		t.Fatal("reopen duplicate claim")
	}
	now = now.Add(5 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 0 || gameplay.Get(first, gameplay.Key(90041, 1)) != 49500 {
		t.Fatal("return/count mismatch")
	}
	row := cfg.Get("GrabPersonalEvent", 30101)
	for i, item := range row.A("items") {
		if gameplay.Get(first, gameplay.Key(13005, gameconfig.Number(item))) < gameconfig.Number(row.A("counts")[i]) {
			t.Fatal("configured reward missing")
		}
	}

	// A second real member loses with a one-soldier army; one offline poll must
	// finish battle and return at event time, without granting a victory reward.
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
	if res := dispatch(ra); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	now = now.Add(30 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(89041, 1)) != 0 || gameplay.Get(first, gameplay.Key(90041, 1)) != 0 {
		t.Fatal("offline losing return mismatch")
	}
	slots, _ = gameplay.WarPersonalSlots(first)
	for _, slot := range slots {
		if slot.ID == 2 && (slot.Battle == nil || slot.Battle.Win || slot.Battle.Own.Die != 1) {
			t.Fatalf("loss %+v", slot.Battle)
		}
	}
	for _, p := range rb.DrainPushes(session()) {
		if p.OpCode == 80090108 {
			save("lostFightPush", p)
		}
	}
	lost := settle(rb, 2)
	if lost.Response.Code != nil {
		t.Fatal(lost.Response)
	}
	save("lost", lost.Response)
	if settle(ra, 2).Response.Code == nil {
		t.Fatal("loss replay accepted")
	}

	// Dispatch a third member, then advance the real shared round before settlement.
	account = members[2]
	if res := call(ra, "warGrab", "getEventList", nil); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	if res := dispatch(ra); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[account].Set(gameplay.Key(90041, 1), 777); return nil })
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(90041, 1)) != 777 {
		t.Fatal("old round overwrote new soldiers")
	}
	teams, _ = gameplay.WarPersonalArmySnapshot(first)
	if len(teams) != 0 {
		t.Fatal("old round team retained")
	}
	// The fourth member changes to another actual guild while an army is away.
	account = members[3]
	if res := call(ra, "warGrab", "getEventList", nil); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	first, _ = a.LoadOrCreate(account, makers[account])
	home = gameplay.Get(first, 21041)
	if res := dispatch(ra); res.Response.Code != nil {
		t.Fatal(res.Response)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		r := rs[account]
		member := u.Guilds[1].Members[r.ID]
		delete(u.Guilds[1].Members, r.ID)
		u.Guilds[2] = &gameplay.UnionData{ID: 2, Level: 3, Members: map[int64]gameplay.UnionMember{r.ID: member}}
		r.Set(1052, 2)
		r.Set(gameplay.Key(90041, 1), 888)
		raw, _ := json.Marshal(u)
		rs[world].Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Second)
	ping()
	first, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(first, gameplay.Key(90041, 1)) != 888 {
		t.Fatal("old guild overwrote new soldiers")
	}
	teams, _ = gameplay.WarPersonalArmySnapshot(first)
	if len(teams) != 0 {
		t.Fatal("old guild team retained")
	}
	// Completed personal armies must never duplicate a later normal home team.
	account = members[0]
	first, _ = a.LoadOrCreate(account, makers[account])
	teams, _ = gameplay.WarPersonalArmySnapshot(first)
	if len(teams) != 0 {
		t.Fatal("inactive personal snapshot duplicated home team")
	}
	if path := os.Getenv("WAR_PERSONAL_BATTLE_FIXTURE"); path != "" {
		raw, _ := json.Marshal(wires)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
