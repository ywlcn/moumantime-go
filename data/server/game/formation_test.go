package game_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"reflect"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestFormationPresetsActivityPersistence(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("formation-verification-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	context := func(s *storage.Store) *message.Context {
		return &message.Context{Store: s, Initialize: user.Initial, Engine: e, ValidateTicket: func(string, int64) (string, bool) { return account, true }}
	}
	ra, rb := game.New(context(a)).Registry, game.New(context(b)).Registry
	s := &message.Session{Account: account, Authenticated: true}
	load := func() *storage.Role {
		t.Helper()
		r, err := a.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	mutate := func(fn func(*storage.Role)) {
		t.Helper()
		_, err := a.Transaction(account, initial, func(r *storage.Role) error { fn(r); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	call := func(mod, op string, v any, ok bool) message.Result {
		t.Helper()
		out, err := ra.Dispatch(s, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: v})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s.%s code=%v err=%v", mod, op, out.Response.Code, err)
		}
		return out
	}
	info := func() gameplay.FormationInfo {
		t.Helper()
		p, err := e.FormationData(load())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	push := func(out message.Result) gameplay.FormationInfo {
		t.Helper()
		for _, p := range out.Pushes {
			if p.OpCode == 2090001 {
				wire, err := msgpack.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(wire, []byte("formations")) || bytes.Contains(wire, []byte("Formations")) {
					t.Fatal("wrong wire field casing")
				}
				var decoded struct {
					Data gameplay.FormationInfo `msgpack:"data"`
				}
				if err = msgpack.Unmarshal(wire, &decoded); err != nil {
					t.Fatal(err)
				}
				return decoded.Data
			}
		}
		t.Fatal("missing formation push")
		return gameplay.FormationInfo{}
	}
	login := func() message.Result {
		return call("user", "login", map[string]any{"playerId": int64(1), "token": "test"}, true)
	}
	p := push(login())
	if len(p.Formations) != 3 || !p.Formations[0].Used || !p.Formations[1].Unlock || p.Formations[2].Unlock {
		t.Fatal("bootstrap", p)
	}
	for _, f := range p.Formations {
		if len(f.Giants) != 25 || len(f.Ploy) != 3 || f.Pet == nil {
			t.Fatal("incomplete client shape")
		}
	}
	before := string(load().Data[gameplay.FormationKey])
	call("formation", "toggle", map[string]any{"index": int64(3)}, false)
	if before != string(load().Data[gameplay.FormationKey]) {
		t.Fatal("locked switch changed data")
	}
	mutate(func(r *storage.Role) {
		for _, mod := range []int64{970, 971, 972, 5005, 5070, 8029} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		for _, id := range []int64{102001, 102002} {
			r.Set(gameplay.Key(1022, id), 1)
			r.Set(gameplay.Key(2022, id), 30)
		}
		for _, id := range []int64{115001, 115018} {
			if er := e.Grant(r, gameplay.NewAward(), id, 1); er != nil {
				t.Fatal(er)
			}
		}
		r.Set(gameplay.Key(16122, 123000), 3)
		r.Set(gameplay.Key(16122, 123001), 2)
		r.Set(gameplay.Key(1024, 1), 102001)
	})
	recommend := func(pets, slots, ploys, levels []any) map[string]any {
		return map[string]any{"petTid": pets, "petSlot": slots, "ployTid": ploys, "ployLevel": levels}
	}
	good := recommend([]any{int64(115001)}, []any{int64(1)}, []any{int64(123000)}, []any{int64(3)})
	push(call("formation", "setPetPloy", good, true))
	if f := info().Formations[0]; f.Giants[0] != 102001 || f.Pet[1] != 115001 || f.Ploy[1] != [2]int64{123000, 3} {
		t.Fatal("active capture", f)
	}
	for _, v := range []map[string]any{
		recommend([]any{int64(115001)}, []any{}, []any{}, []any{}),
		recommend([]any{int64(115001), int64(115001)}, []any{int64(1), int64(2)}, []any{}, []any{}),
		recommend([]any{int64(115018)}, []any{int64(1)}, []any{int64(123000)}, []any{int64(4)}),
		recommend([]any{}, []any{}, []any{int64(123000), int64(123001)}, []any{int64(1), int64(1)}),
		recommend([]any{}, []any{}, []any{int64(123020)}, []any{int64(1)}),
	} {
		before, _ := json.Marshal(load())
		call("formation", "setPetPloy", v, false)
		after, _ := json.Marshal(load())
		if !bytes.Equal(before, after) {
			t.Fatal("failed recommendation partially committed")
		}
	}
	push(call("formation", "toggle", map[string]any{"index": int64(2)}, true))
	if r := load(); gameplay.Get(r, gameplay.Key(1024, 1)) != 0 || gameplay.Get(r, gameplay.Key(7071, 115001)) != 0 || gameplay.Get(r, gameplay.Key(3122, 1)) != 0 {
		t.Fatal("new preset not empty")
	}
	// Ordinary edits must be captured by the shared mutation path.
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(1024, 1), 102002) })
	push(call("formation", "setPetPloy", recommend([]any{int64(115018)}, []any{int64(2)}, []any{int64(123001)}, []any{int64(2)}), true))
	call("activity", "syncFormation", map[string]any{"activity": int64(804), "index": int64(1)}, true)
	var activity struct{ Formation map[int64]json.RawMessage }
	if err = json.Unmarshal(load().Data["activity:804"], &activity); err != nil {
		t.Fatal(err)
	}
	var team struct {
		Giants []struct{ Tid int64 }
		Skills []struct {
			Tid   int64
			Level int64
		}
	}
	if err = json.Unmarshal(activity.Formation[1], &team); err != nil {
		t.Fatal(err)
	}
	if len(team.Giants) != 1 || team.Giants[0].Tid != 102001 {
		t.Fatal("synced current rather than selected preset", string(activity.Formation[1]))
	}
	found := false
	for _, skill := range team.Skills {
		if skill.Tid == 20001 && skill.Level == 3 {
			found = true
		}
	}
	if !found {
		t.Fatal("strategy absent from snapshot")
	}
	if r := load(); gameplay.Get(r, gameplay.Key(1024, 1)) != 102002 || gameplay.Get(r, gameplay.Key(13071, 2)) != 115018 || !info().Formations[1].Used {
		t.Fatal("activity sync changed active preset")
	}
	frozen := string(activity.Formation[1])
	push(call("formation", "toggle", map[string]any{"index": int64(1)}, true))
	if r := load(); gameplay.Get(r, gameplay.Key(1024, 1)) != 102001 || gameplay.Get(r, gameplay.Key(13071, 1)) != 115001 || gameplay.Get(r, gameplay.Key(2122, 1)) != 3 {
		t.Fatal("restore")
	}
	push(call("formation", "setPetPloy", recommend([]any{}, []any{}, []any{}, []any{}), true))
	if err = json.Unmarshal(load().Data["activity:804"], &activity); err != nil || string(activity.Formation[1]) != frozen {
		t.Fatal("frozen activity changed", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "formation", Operation: "toggle", Data: map[string]any{"index": int64(i%2 + 1)}})
			if err != nil || out.Response.Code != nil {
				t.Error("concurrent toggle", err, out.Response.Code)
			}
		}(i)
	}
	wg.Wait()
	p = info()
	used := 0
	for _, f := range p.Formations {
		if f.Used {
			used++
			if f.Giants[0] != gameplay.Get(load(), gameplay.Key(1024, 1)) {
				t.Fatal("active mismatch")
			}
		}
	}
	if used != 1 {
		t.Fatal("multiple active presets")
	}
	c := open()
	defer c.Close()
	reloaded, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := e.FormationData(reloaded)
	if err != nil || !reflect.DeepEqual(saved, p) {
		t.Fatal("reopen mismatch", err)
	}
	p2 := push(login())
	if !reflect.DeepEqual(p2, p) {
		t.Fatal("login reset presets")
	}
	if path := os.Getenv("SHIGUANG_FORMATION_FIXTURE"); path != "" {
		blob, _ := json.MarshalIndent(p2, "", "  ")
		if err = os.WriteFile(path, blob, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("three presets, two routes, rollback, frozen inactive activity snapshot, eight concurrent switches, storage reopen and login push passed")
}
