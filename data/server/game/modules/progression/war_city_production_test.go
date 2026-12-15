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

func TestWarCityProductionRegisteredConcurrentRollbackReopen(t *testing.T) {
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
	prefix := fmt.Sprintf("city-production-%d", time.Now().UnixNano())
	world := prefix + "-world"
	actor := prefix + "-0"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	for i := 0; i < 5; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
	}
	roles, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range members {
			r := rs[acc]
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: now.Unix()}
			r.Set(1052, 1)
			r.Set(3061, now.Unix()-8*86400)
			r.Set(gameplay.Key(2004, 5006), true)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		raw, _ := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		// Explicit end-of-siege fixture: one remaining configured NPC squad and a
		// durable strong army isolate the actual settlement -> production contract.
		r := rs[actor]
		r.Set(gameplay.Key(90041, 1), 50000)
		r.Set(gameplay.Key(89041, 1), 1)
		attacks := map[int64]*gameplay.WarAssault{1: {ID: 1, Kind: 1, UnionID: 1, City: 2061, Round: gameplay.Get(r, 63041), Start: now.Unix(), End: now.Unix() + 7, Path: []int64{2001, 2061}, Stats: gameplay.WarSoldierStats{Soldier: 101, Count: 50000, Power: 100000000000000}}}
		raw, _ = json.Marshal(attacks)
		if r.Data == nil {
			r.Data = map[string]json.RawMessage{}
		}
		r.Data["war:assault"] = raw
		territory := gameplay.WarTerritory{Next: 1, Cities: map[int64]*gameplay.WarCityBattle{2061: {City: 2061, Round: gameplay.Get(r, 63041), NPC: map[int64]int64{207: 1}}}}
		raw, _ = json.Marshal(territory)
		rs[world].Data["war:territory"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerWarMass(reg, world)
		return reg
	}
	ra, rb := mk(a), mk(b)
	wires := map[string]string{}
	save := func(key string, v any) {
		raw, er := msgpack.Marshal(v)
		if er != nil {
			t.Fatal(er)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	call := func(reg *message.Registry, op string) message.Result {
		out, er := reg.Dispatch(&message.Session{Account: actor, RoleID: roles[actor].ID, Authenticated: true}, proto.Request{Sequence: 9, Module: "war", Operation: op})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	now = now.Add(7 * time.Second)
	enter := call(ra, "enter")
	if enter.Response.Code != nil {
		t.Fatalf("enter: %+v", enter.Response)
	}
	initial, _ := a.LoadOrCreate(actor, makers[actor])
	if gameplay.Get(initial, 71041) != 2 || gameplay.Get(initial, 21041) != 2001 {
		t.Fatal("real season map missing")
	}
	snap, _ := initial.Snapshot()
	save("initial", snap)
	if gameplay.Get(initial, gameplay.Key(38041, 2001)) != 0 || gameplay.Get(initial, gameplay.Key(38041, 2061)) != 1 {
		t.Fatal("production did not require actual capture")
	}
	before := gameplay.Get(initial, gameplay.Key(13005, 110365))
	now = now.Add(61 * time.Second)
	var wg sync.WaitGroup
	var wins atomic.Int32
	var wireMu sync.Mutex
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out := call(reg, "settleBuild")
			if out.Response.Code == nil {
				wireMu.Lock()
				save("claim", out.Response)
				wireMu.Unlock()
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("claim winners=%d", wins.Load())
	}
	saved, _ := a.LoadOrCreate(actor, makers[actor])
	if gameplay.Get(saved, gameplay.Key(13005, 110365))-before != 600 {
		t.Fatal("wrong original per-minute production")
	}
	now = now.Add(59 * time.Second)
	if call(ra, "settleBuild").Response.Code != nil {
		t.Fatal("fractional minute lost")
	}
	c := open()
	defer c.Close()
	rc := mk(c)
	now = now.Add(4 * 24 * time.Hour)
	sentinel := errors.New("rollback city award")
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.WarSettleBuild(rs[world], rs[actor])
		if er != nil {
			return er
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	rolled, _ := c.LoadOrCreate(actor, makers[actor])
	if gameplay.Get(rolled, gameplay.Key(13005, 110365))-before != 1200 {
		t.Fatal("rollback changed inventory")
	}
	if call(rc, "settleBuild").Response.Code != nil {
		t.Fatal("reopened claim failed")
	}
	final, _ := c.LoadOrCreate(actor, makers[actor])
	expected := int64(1200) + cfg.Constants.N("WAR_SETTLE_LIMIT_DURATION")/60*600
	if gameplay.Get(final, gameplay.Key(13005, 110365))-before != expected {
		t.Fatalf("cap not applied %d", gameplay.Get(final, gameplay.Key(13005, 110365))-before)
	}
	if call(rc, "settleBuild").Response.Code == nil {
		t.Fatal("empty claim succeeded")
	}
	// Rejoining cannot manufacture a reward for time outside the guild.
	now = now.Add(time.Hour)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		g := u.Guilds[1]
		m := g.Members[rs[actor].ID]
		m.Joined = now.Unix()
		g.Members[m.ID] = m
		raw, _ := json.Marshal(u)
		rs[world].Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if call(rc, "settleBuild").Response.Code == nil {
		t.Fatal("rejoin harvested absent time")
	}
	// The denied claim rolls back; enter commits the new membership anchor.
	if call(rc, "enter").Response.Code != nil {
		t.Fatal("rejoin enter failed")
	}
	now = now.Add(time.Minute)
	if call(rc, "settleBuild").Response.Code != nil {
		t.Fatal("rejoin minute not produced")
	}
	// Losing ownership preserves the minute earned before the loss, then stops.
	now = now.Add(time.Minute)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var w gameplay.WarTerritory
		if er := json.Unmarshal(rs[world].Data["war:territory"], &w); er != nil {
			return er
		}
		if er := e.WarRecordCityOwnership(rs[world], 2061, 0); er != nil {
			return er
		}
		_, _, er := e.WarTerritoryProject(rs[world], rs[actor], rs)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if call(rc, "settleBuild").Response.Code != nil {
		t.Fatal("earned production lost after ownership loss")
	}
	if call(rc, "settleBuild").Response.Code == nil {
		t.Fatal("unowned city kept producing")
	}
	now = now.Add(7 * 24 * time.Hour)
	if call(rc, "enter").Response.Code != nil {
		t.Fatal("new round entry failed")
	}
	if call(rc, "settleBuild").Response.Code == nil {
		t.Fatal("old round city kept producing")
	}
	if file := os.Getenv("WAR_CITY_PRODUCTION_FIXTURE"); file != "" {
		raw, _ := json.Marshal(wires)
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}

}

func TestWarCityProductionOwnershipTimeline(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"online", "offline-a-first", "offline-b-first", "cross-round"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
			start := now.Unix()
			e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
			var store *storage.Store
			if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
				store, err = storage.OpenConfig(p)
			} else {
				store, err = storage.New(t.TempDir())
			}
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			prefix := fmt.Sprintf("city-timeline-%d", time.Now().UnixNano())
			world := prefix + "-world"
			accounts := []string{}
			makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
			for i := 0; i < 10; i++ {
				acc := fmt.Sprintf("%s-%d", prefix, i)
				accounts = append(accounts, acc)
				makers[acc] = func() *storage.Role { return user.Initial(acc) }
			}
			rs, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}, 2: {ID: 2, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
				for i, acc := range accounts {
					r := rs[acc]
					gid := int64(i/5 + 1)
					u.Guilds[gid].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: start}
					r.Set(1052, gid)
					r.Set(3061, start-8*86400)
					r.Set(gameplay.Key(2004, 5006), true)
					if er := e.WarFoundationSync(r); er != nil {
						return er
					}
				}
				raw, _ := json.Marshal(u)
				rs[world].Data = map[string]json.RawMessage{"unions": raw}
				w := gameplay.WarTerritory{Cities: map[int64]*gameplay.WarCityBattle{2061: {City: 2061, Round: gameplay.Get(rs[accounts[0]], 63041), NPC: map[int64]int64{207: 0}}}}
				raw, _ = json.Marshal(w)
				rs[world].Data["war:territory"] = raw
				return e.WarRecordCityOwnership(rs[world], 2061, 1)
			})
			if er != nil {
				t.Fatal(er)
			}
			reg := message.NewRegistry()
			m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
			m.registerWarMass(reg, world)
			sessions := []*message.Session{{Account: accounts[0], RoleID: rs[accounts[0]].ID, Authenticated: true}, {Account: accounts[5], RoleID: rs[accounts[5]].ID, Authenticated: true}}
			call := func(i int, op string) message.Result {
				out, er := reg.Dispatch(sessions[i], proto.Request{Sequence: 7, Module: "war", Operation: op})
				if er != nil {
					t.Fatal(er)
				}
				return out
			}
			for i := 0; i < 2; i++ {
				if call(i, "enter").Response.Code != nil {
					t.Fatal("initial entry failed")
				}
			}
			before := []int64{gameplay.Get(rs[accounts[0]], gameplay.Key(13005, 110365)), gameplay.Get(rs[accounts[5]], gameplay.Key(13005, 110365))}
			for _, ev := range []struct{ at, owner int64 }{{120, 2}, {300, 1}} {
				if mode == "cross-round" && ev.at == 300 {
					continue
				}
				now = time.Unix(start+ev.at, 0)
				_, er = store.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarRecordCityOwnership(rs[world], 2061, ev.owner) })
				if er != nil {
					t.Fatal(er)
				}
				if mode == "online" {
					for i := 0; i < 2; i++ {
						if call(i, "enter").Response.Code != nil {
							t.Fatal("online transition failed")
						}
					}
				}
			}
			now = time.Unix(start+420, 0)
			if mode == "cross-round" {
				now = time.Unix(start+7*86400, 0)
				_, er = store.TransactionMany(makers, func(roles map[string]*storage.Role) error {
					for _, acc := range accounts {
						if er := e.WarFoundationSync(roles[acc]); er != nil {
							return er
						}
					}
					r := roles[accounts[5]]
					r.Set(gameplay.Key(90041, 1), 50000)
					r.Set(gameplay.Key(89041, 1), 1)
					a := map[int64]*gameplay.WarAssault{1: {ID: 99, Kind: 1, UnionID: 2, City: 2061, Round: gameplay.Get(r, 63041), Start: now.Unix() - 7, End: now.Unix(), Path: []int64{2001, 2061}, Stats: gameplay.WarSoldierStats{Soldier: 101, Count: 50000, Power: 100000000000000}}}
					raw, _ := json.Marshal(a)
					if r.Data == nil {
						r.Data = map[string]json.RawMessage{}
					}
					r.Data["war:assault"] = raw
					return e.WarAssaultSettle(roles[world], r, roles)
				})
				if er != nil {
					t.Fatal(er)
				}
				shared, er := store.LoadOrCreate(world, makers[world])
				if er != nil {
					t.Fatal(er)
				}
				var w gameplay.WarTerritory
				if er = json.Unmarshal(shared.Data["war:territory"], &w); er != nil {
					t.Fatal(er)
				}
				if w.Archive[2][2061] == nil || w.Cities[2061].Round != 3 {
					t.Fatal("new round failed to archive old ownership")
				}
			}

			order := []int{0, 1}
			if mode == "offline-b-first" {
				order = []int{1, 0}
			}
			for _, i := range order {
				if call(i, "settleBuild").Response.Code != nil {
					t.Fatal("delayed claim failed")
				}
			}
			for i, acc := range []string{accounts[0], accounts[5]} {
				r, er := store.LoadOrCreate(acc, makers[acc])
				if er != nil {
					t.Fatal(er)
				}
				want := []int64{2400, 1800}[i]
				if mode == "cross-round" {
					want = []int64{1200, cfg.Constants.N("WAR_SETTLE_LIMIT_DURATION") / 60 * 600}[i]
				}
				if got := gameplay.Get(r, gameplay.Key(13005, 110365)) - before[i]; got != want {
					t.Fatalf("%s actor%d got%d want%d", mode, i, got, want)
				}
				if call(i, "settleBuild").Response.Code == nil {
					t.Fatal("replayed historical interval paid twice")
				}
			}
			if mode == "cross-round" {
				_, er = store.TransactionMany(makers, func(roles map[string]*storage.Role) error {
					r := roles[accounts[0]]
					// Deliberately corrupt only the stale round projection; 3061 no longer controls world time.
					r.Set(63041, 2)
					r.Set(gameplay.Key(90041, 1), 50000)
					r.Set(gameplay.Key(89041, 1), 1)
					a := map[int64]*gameplay.WarAssault{1: {ID: 100, Kind: 1, UnionID: 1, City: 2061, Round: gameplay.Get(r, 63041), Start: now.Unix() - 7, End: now.Unix(), Path: []int64{2001, 2061}, Stats: gameplay.WarSoldierStats{Soldier: 101, Count: 50000, Power: 100000000000000}}}
					raw, _ := json.Marshal(a)
					r.Data["war:assault"] = raw
					return e.WarAssaultSettle(roles[world], r, roles)
				})
				if !gameplay.IsRefusal(er) {
					t.Fatalf("older round overwrite not rejected: %v", er)
				}
				shared, _ := store.LoadOrCreate(world, makers[world])
				var w gameplay.WarTerritory
				_ = json.Unmarshal(shared.Data["war:territory"], &w)
				if w.Cities[2061].Round != 3 || w.Archive[2][2061].Owner != 2 {
					t.Fatal("older round damaged live or archived territory")
				}
			}

		})
	}
}
