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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWarAssaultRegisteredLossCaptureConcurrentReopen(t *testing.T) {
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
	prefix := fmt.Sprintf("siege-%d", time.Now().UnixNano())
	world, actor := prefix+"-world", prefix+"-1"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	for i := 1; i <= 5; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
	}
	rs, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Leader: rs[actor].ID, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range members {
			r := rs[acc]
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc}
			r.Set(1052, 1)
			r.Set(3061, now.Unix()-2*86400)
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2021, 1), 101)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		raw, er := json.Marshal(u)
		if er != nil {
			return er
		}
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
		m.registerWarMovement(reg, world)
		m.registerWarIntel(reg, world)
		m.registerWarAssault(reg, world)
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
	snap, _ := rs[actor].Snapshot()
	save("initial", snap)
	call := func(reg *message.Registry, op string, data any) message.Result {
		out, er := reg.Dispatch(&message.Session{Account: actor, RoleID: rs[actor].ID, Authenticated: true}, proto.Request{Sequence: 17, Module: "war", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	good := func(key, op string, data any) message.Result {
		out := call(ra, op, data)
		if out.Response.Code != nil {
			t.Fatalf("%s refused %+v", op, out.Response)
		}
		save(key, out.Response)
		save(key+"Pushes", out.Pushes)
		return out
	}
	now = now.Add(time.Hour)
	good("summon", "summon", map[string]any{"summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(1000)}}})
	attack := map[string]any{"soldierType": int64(1), "pathList": []any{int64(1001), int64(1002)}}
	good("weakDeparture", "dispatch", attack)
	queue := good("attackQueue", "getAttackers", map[string]any{"tid": int64(1002), "unionId": int64(1)}).Response.Data.(map[string]any)
	if len(queue["queue"].([]any)) != 1 {
		t.Fatal("actual attack absent from queue")
	}
	now = now.Add(8 * time.Second)
	good("weakLoss", "ping", map[string]any{"cityList": []any{int64(1002)}})
	weak, err := a.LoadOrCreate(actor, makers[actor])
	if err != nil || gameplay.Get(weak, gameplay.Key(90041, 1)) != 900 || gameplay.Get(weak, gameplay.Key(89041, 1)) != 2 {
		t.Fatal("real loss/return missing", err)
	}
	now = now.Add(15 * time.Second)
	good("weakReturned", "enter", nil)
	// Mature isolated fixture and an already damaged neutral city exercise the
	// last two configured NPC squads; no config or live role is changed.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[actor]
		r.Set(gameplay.Key(2021, 1), 124)
		r.Set(gameplay.Key(51041, 1), 50)
		r.Set(gameplay.Key(90041, 1), 50000)
		if er := e.WarFoundationSync(r); er != nil {
			return er
		}
		var v gameplay.WarTerritory
		if er := json.Unmarshal(rs[world].Data["war:territory"], &v); er != nil {
			return er
		}
		v.Cities[1002].NPC[95] = 2
		raw, er := json.Marshal(v)
		if er != nil {
			return er
		}
		rs[world].Data["war:territory"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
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
			if call(reg, "dispatch", attack).Response.Code == nil {
				successes.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("duplicate attack deployment %d", successes.Load())
	}
	c := open()
	defer c.Close()
	ra = mk(c)
	now = now.Add(30 * time.Second)
	abort := errors.New("rollback siege capture")
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := e.WarAssaultSettle(rs[world], rs[actor], rs); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal("capture rollback fixture", err)
	}
	rolled, err := c.LoadOrCreate(actor, makers[actor])
	if err != nil || gameplay.Get(rolled, gameplay.Key(90041, 1)) != 50000 {
		t.Fatal("capture rollback consumed troops", err)
	}
	good("capture", "enter", nil)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if call(ra, "ping", map[string]any{"cityList": []any{int64(1002)}}).Response.Code != nil {
				t.Error("replayed settlement refused")
			}
		}()
	}
	wg.Wait()
	defender := good("capturedDefenders", "getDefenders", map[string]any{"tid": int64(1002)}).Response.Data.(map[string]any)
	if len(defender["npcList"].([]any)) != 0 || len(defender["defendList"].([]any)) != 1 {
		t.Fatal("captured defenders not persistent", defender)
	}
	final, err := c.LoadOrCreate(actor, makers[actor])
	if err != nil || gameplay.Get(final, gameplay.Key(90041, 1)) != 49005 || gameplay.Get(final, gameplay.Key(82041, 1)) != 2 {
		t.Fatal("capture loss/count mismatch", err, gameplay.Get(final, gameplay.Key(90041, 1)), gameplay.Get(final, gameplay.Key(82041, 1)))
	}
	shared, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	var territory gameplay.WarTerritory
	if err = json.Unmarshal(shared.Data["war:territory"], &territory); err != nil {
		t.Fatal(err)
	}
	if territory.Cities[1002].Owner != 1 || territory.Cities[1002].NPC[95] != 0 {
		t.Fatal("capture ownership missing")
	}
	var honor gameplay.HonorLedger
	if err = json.Unmarshal(shared.Data["union:honor:simulation:v1"], &honor); err != nil {
		t.Fatal(err)
	}
	if honor.Guilds[1] == nil || honor.Guilds[1].Honor != 2 || len(honor.Events) != 1 {
		t.Fatal("siege honor duplicated or missing", honor.Guilds[1])
	}
	good("leaveCaptured", "recallTeam", map[string]any{"tid": int64(1)})
	now = now.Add(15 * time.Second)
	good("homeAfterCapture", "enter", nil)
	nextAttack := map[string]any{"soldierType": int64(1), "pathList": []any{int64(1001), int64(1002), int64(1003)}}
	good("nextAttack", "dispatch", nextAttack)
	now = now.Add(3 * time.Second)
	back := good("cancelAttack", "recallTeam", map[string]any{"tid": int64(1)}).Response.Data.(map[string]any)
	if back["target"].(int64) != 1001 || back["endTime"].(int64)-now.Unix() != 3 {
		t.Fatal("attack recall did not preserve progress")
	}
	now = now.Add(4 * time.Second)
	good("cancelledHome", "enter", nil)
	good("leaveUnionAttack", "dispatch", nextAttack)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[1].Members, rs[actor].ID)
		raw, _ := json.Marshal(u)
		rs[world].Data["unions"] = raw
		rs[actor].Set(1052, 0)
		return e.Sync(rs[actor])
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	returned, err := c.Transaction(actor, makers[actor], func(r *storage.Role) error { return e.Sync(r) })
	if err != nil || gameplay.Get(returned, gameplay.Key(89041, 1)) != 0 {
		t.Fatal("retired alliance attack stranded troops", err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		u.Guilds[1].Members[rs[actor].ID] = gameplay.UnionMember{ID: rs[actor].ID, Account: actor}
		raw, _ := json.Marshal(u)
		rs[world].Data["unions"] = raw
		rs[actor].Set(1052, 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	good("defendCaptured", "defend", attack)
	now = now.Add(15 * time.Second)
	good("stationCaptured", "enter", nil)
	now = now.Add(7 * 24 * time.Hour)
	good("seasonReturn", "enter", nil)
	roundRole, err := c.LoadOrCreate(actor, makers[actor])
	if err != nil || gameplay.Get(roundRole, gameplay.Key(82041, 1)) != 1 || gameplay.Get(roundRole, gameplay.Key(89041, 1)) != 0 || gameplay.Get(roundRole, 71041) != 2 || gameplay.Get(roundRole, 21041) != 2001 {
		t.Fatal("new round retained old capture or garrison", err)
	}
	if p := os.Getenv("WAR_ASSAULT_FIXTURE"); p != "" {
		raw, _ := json.MarshalIndent(wires, "", "  ")
		if er := os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}

func TestWarAssaultWorldEventOrder(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct{ Early, Late, EarlyCount, LateCount int64 }
	expected := map[bool]*outcome{}
	for _, mode := range []string{"early-first", "late-first", "offline", "weak-early-first", "weak-late-first", "weak-offline", "tie-late-first", "tie-offline"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
			weak := strings.HasPrefix(mode, "weak-")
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
			prefix := fmt.Sprintf("siege-order-%d", time.Now().UnixNano())
			world := prefix + "-world"
			makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
			accounts := []string{}
			for i := 0; i < 5; i++ {
				acc := fmt.Sprintf("%s-%d", prefix, i)
				accounts = append(accounts, acc)
				makers[acc] = func() *storage.Role { return user.Initial(acc) }
			}
			_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
				for i, acc := range accounts {
					r := rs[acc]
					u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc}
					r.Set(1052, 1)
					r.Set(3061, start-2*86400)
					r.Set(gameplay.Key(2004, 5006), true)
					if er := e.WarFoundationSync(r); er != nil {
						return er
					}
					if i > 1 {
						continue
					}
					// Explicit persistent battle fixture: both teams have overwhelming power,
					// so this test isolates the event scheduler, not soldier-source arithmetic.
					r.Set(gameplay.Key(90041, 1), 50000)
					r.Set(gameplay.Key(89041, 1), 1)
					offset := int64(i * 3)
					if strings.HasPrefix(mode, "tie-") {
						offset = 0
					}
					attacks := map[int64]*gameplay.WarAssault{1: {ID: int64(i + 1), Kind: 1, UnionID: 1, City: 1002, Round: gameplay.Get(r, 63041), Start: start + offset, End: start + 14 + offset, Path: []int64{1001, 1002}, Stats: gameplay.WarSoldierStats{Soldier: 101, Count: 50000, Power: 1000000000000}}}
					if weak {
						attacks[1].Stats.Power = 1
					}
					raw, _ := json.Marshal(attacks)
					if r.Data == nil {
						r.Data = map[string]json.RawMessage{}
					}
					r.Data["war:assault"] = raw
				}
				raw, _ := json.Marshal(u)
				rs[world].Data = map[string]json.RawMessage{"unions": raw}
				territory := gameplay.WarTerritory{Next: 2, Cities: map[int64]*gameplay.WarCityBattle{1002: {City: 1002, Round: gameplay.Get(rs[accounts[0]], 63041), NPC: map[int64]int64{95: 3}}}}
				raw, _ = json.Marshal(territory)
				rs[world].Data["war:territory"] = raw
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			ticks := []int64{14, 17, 20, 21, 24, 60}
			if strings.HasSuffix(mode, "offline") {
				ticks = []int64{20, 60}
			}
			for _, tick := range ticks {
				now = time.Unix(start+tick, 0)
				order := []int{0, 1}
				if strings.HasSuffix(mode, "late-first") {
					order = []int{1, 0}
				}
				for _, i := range order {
					_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
						if er := e.WarAssaultSettle(rs[world], rs[accounts[i]], rs); er != nil {
							return er
						}
						for _, acc := range accounts {
							if er := e.WarMovementSync(rs[acc]); er != nil {
								return er
							}
						}
						return nil
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				if weak && tick == 20 {
					for i, acc := range accounts[:2] {
						r, _ := store.LoadOrCreate(acc, makers[acc])
						var moves map[int64]*gameplay.WarMovement
						_ = json.Unmarshal(r.Data["war:movement"], &moves)
						m := moves[1]
						if m == nil || m.State != 2 || m.Begin != start+14+int64(i*3) || m.End != start+21+int64(i*3) || m.Start != 1002 || m.Target != 1001 {
							t.Fatalf("event-time return differs: %+v", m)
						}
					}
				}
			}
			got := outcome{}
			for i := 0; i < 2; i++ {
				r, er := store.LoadOrCreate(accounts[i], makers[accounts[i]])
				if er != nil {
					t.Fatal(er)
				}
				var attacks map[int64]*gameplay.WarAssault
				if er = json.Unmarshal(r.Data["war:assault"], &attacks); er != nil {
					t.Fatal(er)
				}
				a := attacks[1]
				if !a.Finished || a.Won == weak {
					t.Fatalf("unfinished team: %+v", a)
				}
				if i == 0 {
					got.Early = a.Kills
					got.EarlyCount = gameplay.Get(r, gameplay.Key(90041, 1))
				} else {
					got.Late = a.Kills
					got.LateCount = gameplay.Get(r, gameplay.Key(90041, 1))
				}
			}
			if weak {
				for _, acc := range accounts[:2] {
					r, _ := store.LoadOrCreate(acc, makers[acc])
					var move map[int64]*gameplay.WarMovement
					_ = json.Unmarshal(r.Data["war:movement"], &move)
					if move[1] == nil || move[1].State != 0 || move[1].End != 0 || move[1].Target != 1001 {
						t.Fatalf("offline failure return differs: %+v", move[1])
					}
				}
				if got.EarlyCount != 45000 || got.LateCount != 45000 {
					t.Fatalf("loss %+v", got)
				}
			}
			if !weak && (got.Early != 2 || got.Late != 1) {
				t.Fatalf("event priority lost: %+v", got)
			}
			if expected[weak] == nil {
				expected[weak] = &got
			} else if got != *expected[weak] {
				t.Fatalf("polling changes outcome: got %+v want %+v", got, *expected[weak])
			}
		})
	}
}
