package progression

import (
	"encoding/base64"
	"encoding/json"
	"errors"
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

func TestWarIntelRegisteredLiveGarrisonAndNPC(t *testing.T) {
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
	prefix := fmt.Sprintf("war-intel-%d", time.Now().UnixNano())
	world, p1, p2 := prefix+"-world", prefix+"-1", prefix+"-2"
	inits := map[string]func() *storage.Role{}
	for _, acc := range []string{world, p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"} {
		inits[acc] = func() *storage.Role { return user.Initial(acc) }
	}
	roles, err := a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 5, Leader: rs[p1].ID, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range []string{p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"} {
			r := rs[acc]
			r.Set(1052, 1)
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc}
			r.Set(3061, now.Unix()-2*86400)
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2021, 1), 101)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		// Fixture represents another member already residing in an adjacent city; no live account is edited.
		rs[p2].Set(21041, 1002)
		raw, er := json.Marshal(u)
		if er != nil {
			return er
		}
		if rs[world].Data == nil {
			rs[world].Data = map[string]json.RawMessage{}
		}
		rs[world].Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerWarMass(reg, world)
		m.registerWarMovement(reg, world)
		m.registerWarIntel(reg, world)
		return reg
	}
	ra, rb := mk(a), mk(b)
	wires := map[string]string{}
	save := func(k string, v any) {
		raw, er := msgpack.Marshal(v)
		if er != nil {
			t.Fatal(er)
		}
		wires[k] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, _ := roles[p1].Snapshot()
	save("initial", snap)
	call := func(reg *message.Registry, op string, args any) message.Result {
		out, er := reg.Dispatch(&message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}, proto.Request{Sequence: 12, Module: "war", Operation: op, Data: args})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	good := func(key, op string, args any) message.Result {
		out := call(ra, op, args)
		if out.Response.Code != nil {
			t.Fatalf("%s refused %+v", op, out.Response)
		}
		save(key, out.Response)
		return out
	}
	now = now.Add(time.Hour)
	good("summon", "summon", map[string]any{"summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(1000)}}})
	for _, args := range []any{map[string]any{"soldierType": int64(1), "count": int64(999)}, map[string]any{"soldierType": 1.5, "count": int64(1000)}} {
		if call(ra, "homeDefend", args).Response.Code == nil {
			t.Fatal("bad defense accepted")
		}
	}
	var successes atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			if call(reg, "homeDefend", map[string]any{"soldierType": int64(1), "count": int64(1000)}).Response.Code == nil {
				successes.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("duplicate deployment %d", successes.Load())
	}
	good("home", "enter", nil)
	homeIntel := good("homeIntel", "getDefenders", map[string]any{"tid": int64(1001)}).Response.Data.(map[string]any)
	if len(homeIntel["teamList"].([]any)) != 1 || len(homeIntel["npcList"].([]any)) == 0 || len(homeIntel["roleIdList"].([]any)) != 4 {
		t.Fatal("incomplete real home defenders", homeIntel)
	}
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out := call(reg, "getDefenders", map[string]any{"tid": int64(1001)})
			if out.Response.Code != nil {
				t.Error("concurrent inspection refused")
				return
			}
			if len(out.Response.Data.(map[string]any)["teamList"].([]any)) != 1 {
				t.Error("concurrent inspection lost committed garrison")
			}
		}(i)
	}
	wg.Wait()
	for _, q := range []struct {
		op   string
		data any
	}{{"getDefenders", map[string]any{"tid": int64(9999999)}}, {"getUnionTeamInfo", map[string]any{"unionId": int64(99999)}}, {"getAttackers", map[string]any{"tid": int64(1001), "unionId": int64(1), "extra": true}}} {
		if call(ra, q.op, q.data).Response.Code == nil {
			t.Fatal("invalid inspection accepted", q)
		}
	}
	good("recallHome", "recallTeam", map[string]any{"tid": int64(1)})
	abort := errors.New("abort after movement write")
	_, err = a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		_, er := e.WarMovementCommand(rs[world], rs[p1], rs, "defend", gameconfig.Row{"soldierType": int64(1), "pathList": []any{int64(1001), int64(1002)}})
		if er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal("rollback fixture", err)
	}
	rolled, er := a.LoadOrCreate(p1, inits[p1])
	if er != nil || gameplay.Get(rolled, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("movement rollback failed", er)
	}
	for _, path := range [][]any{{int64(1001), int64(1015)}, {int64(1002)}, {int64(1001), int64(1001)}} {
		if call(ra, "defend", map[string]any{"soldierType": int64(1), "pathList": path}).Response.Code == nil {
			t.Fatal("invalid route accepted")
		}
	}
	good("depart", "defend", map[string]any{"soldierType": int64(1), "pathList": []any{int64(1001), int64(1002)}})
	queue := call(ra, "getAttackers", map[string]any{"tid": int64(1002), "unionId": int64(1)})
	if queue.Response.Code != nil || len(queue.Response.Data.(map[string]any)["queue"].([]any)) != 0 {
		t.Fatal("friendly defense leaked into attack queue")
	}
	if call(ra, "homeDefend", map[string]any{"soldierType": int64(1), "count": int64(1000)}).Response.Code == nil {
		t.Fatal("deployed soldiers reused")
	}
	c := open()
	defer c.Close()
	ra = mk(c)
	now = now.Add(15 * time.Second)
	good("arrive", "enter", nil)
	def := good("defenderIntel", "getDefenders", map[string]any{"tid": int64(1002)}).Response.Data.(map[string]any)
	if len(def["defendList"].([]any)) != 1 {
		t.Fatal("missing actual allied garrison", def)
	}
	union := good("unionIntel", "getUnionTeamInfo", map[string]any{"unionId": int64(1)}).Response.Data.(map[string]any)
	if len(union["teamList"].([]any)) != 1 {
		t.Fatal("missing actual union garrison", union)
	}
	good("return", "recallTeam", map[string]any{"tid": int64(1)})
	if call(ra, "recallTeam", map[string]any{"tid": int64(1)}).Response.Code == nil {
		t.Fatal("return restarted")
	}
	now = now.Add(15 * time.Second)
	good("returned", "ping", map[string]any{"cityList": []any{int64(1001), int64(1002)}})
	last := good("returnedEnter", "enter", nil)
	save("returnedPushes", last.Pushes)
	r, err := c.LoadOrCreate(p1, inits[p1])
	if err != nil || gameplay.Get(r, gameplay.Key(89041, 1)) != 0 || gameplay.Get(r, gameplay.Key(90041, 1)) != 1000 {
		t.Fatal("return lost state or soldiers", err)
	}
	good("departMid", "defend", map[string]any{"soldierType": int64(1), "pathList": []any{int64(1001), int64(1002)}})
	now = now.Add(3 * time.Second)
	mid := good("recallMid", "recallTeam", map[string]any{"tid": int64(1)}).Response.Data.(map[string]any)
	if mid["start"].(int64) != 1002 || mid["target"].(int64) != 1001 || mid["endTime"].(int64)-now.Unix() != 3 || mid["endTime"].(int64)-mid["startTime"].(int64) != 7 {
		t.Fatal("midway return position/time mismatch", mid)
	}
	now = now.Add(4 * time.Second)
	good("midHome", "enter", nil)
	good("departLeave", "defend", map[string]any{"soldierType": int64(1), "pathList": []any{int64(1001), int64(1002)}})
	now = now.Add(15 * time.Second)
	good("stationLeave", "enter", nil)
	_, err = c.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[1].Members, rs[p1].ID)
		raw, er := json.Marshal(u)
		if er != nil {
			return er
		}
		rs[world].Data["unions"] = raw
		rs[p1].Set(1052, 0)
		return e.Sync(rs[p1])
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err = c.LoadOrCreate(p1, inits[p1])
	if err != nil || gameplay.Get(r, gameplay.Key(89041, 1)) != 2 {
		t.Fatal("leaving union retained foreign garrison", err)
	}
	now = now.Add(15 * time.Second)
	r, err = c.Transaction(p1, inits[p1], func(r *storage.Role) error { return e.Sync(r) })
	if err != nil || gameplay.Get(r, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("ordinary sync failed to return after leaving", err)
	}
	if p := os.Getenv("WAR_INTEL_FIXTURE"); p != "" {
		raw, _ := json.MarshalIndent(wires, "", "  ")
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
