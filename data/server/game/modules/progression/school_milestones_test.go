package progression

import (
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
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchoolMilestonesActualOfficerDebateAchievementsAndTrial(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(1800000000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(clock.Load(), 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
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
	account := fmt.Sprintf("school-milestone-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	seed := func(fn func(*storage.Role)) {
		t.Helper()
		if _, er := a.Transaction(account, init, func(r *storage.Role) error { fn(r); return nil }); er != nil {
			t.Fatal(er)
		}
	}
	seed(func(r *storage.Role) {
		r.Set(gameplay.Key(2004, 3101), true)
		r.Set(gameplay.Key(27112, 1), 5)
		r.Set(gameplay.Key(1022, 102033), 1)
	})
	role, err := a.LoadOrCreate(account, init)
	if err != nil {
		t.Fatal(err)
	}
	sess := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	registry := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerSchoolMilestones(reg)
		return reg
	}
	ra, rb := registry(a), registry(b)
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(sess, proto.Request{Sequence: 89, Module: "school", Operation: op, Data: data})
	}
	wires := map[string][]byte{}
	snapshotWire := func(name string) {
		t.Helper()
		r, er := a.LoadOrCreate(account, init)
		if er != nil {
			t.Fatal(er)
		}
		attrs := []any{}
		for key, v := range r.Attributes {
			id, er := strconv.ParseInt(key, 10, 64)
			if er != nil {
				t.Fatal(er)
			}
			attrs = append(attrs, id, v)
		}
		wires[name], er = msgpack.Marshal(proto.Response{Sequence: 88, Changed: attrs})
		if er != nil {
			t.Fatal(er)
		}
	}
	snapshotWire("bootstrap")
	check := func(op string, data any, want bool) message.Result {
		t.Helper()
		out, er := call(ra, op, data)
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatal(op, out.Response.Code, er)
		}
		if want {
			wires[op], er = msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
		}
		return out
	}
	load := func() *storage.Role {
		t.Helper()
		r, er := b.LoadOrCreate(account, init)
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	power, err := e.SchoolMissionPower(load(), []int64{102033}, 1001)
	if err != nil || power != 6 {
		t.Fatal("original officer and matching trend formula", power, err)
	}
	check("missionFight", map[string]any{"tidList": []any{102095}}, false)
	check("missionFight", map[string]any{"tidList": []any{102033, 102033}}, false)
	award := check("missionFight", map[string]any{"tidList": []any{102033}}, true).Response.Data.(*gameplay.Award)
	if len(award.IDs) != 2 || gameplay.Get(load(), 34112) != 1001 || gameplay.Get(load(), gameplay.Key(13005, 110198)) != 8000 {
		t.Fatal("actual configured mission award", award)
	}
	check("missionFight", map[string]any{"tidList": []any{102033}}, false)
	clock.Add(1)
	check("missionFight", map[string]any{"tidList": []any{102033}}, false)
	seed(func(r *storage.Role) { r.Set(gameplay.Key(27112, 1), 20) })
	var winners atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg, "missionFight", map[string]any{"tidList": []any{102033}})
			if er != nil {
				t.Error(er)
			} else if out.Response.Code == nil {
				winners.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if winners.Load() != 1 || gameplay.Get(load(), 34112) != 1002 || gameplay.Get(load(), gameplay.Key(13005, 110198)) != 18000 {
		t.Fatal("same-clock debate duplicate", winners.Load())
	}
	check("activeLimit", nil, true)
	until := gameplay.Get(load(), gameplay.Key(1096, 3))
	check("activeLimit", nil, false)
	if until != clock.Load()+600 || gameplay.Get(load(), 42112) != 1 || gameplay.Get(load(), gameplay.Key(2096, 3)) != 0 {
		t.Fatal("trial entitlement", until)
	}
	seed(func(r *storage.Role) { r.Set(gameplay.Key(27112, 2), 3) })
	snapshotWire("achievementState")
	check("gainAchieveAward", map[string]any{"tid": 1}, false)
	check("gainAchieveAward", map[string]any{"tid": 2}, true)
	if gameplay.Get(load(), gameplay.Key(7112, 2)) != 1 || gameplay.Get(load(), gameplay.Key(27112, 2)) != 3 {
		t.Fatal("achievement consumed real officer")
	}
	upgrades := check("gainAllAchieveAward", nil, true).Response.Data.([]gameplay.SchoolAchieveChange)
	if len(upgrades) != 1 || upgrades[0].Tid != 2 || upgrades[0].FromIdx != 1 || upgrades[0].EndIdx != 2 {
		t.Fatal("original achievement result shape", upgrades)
	}
	check("gainAllAchieveAward", nil, false)
	var observed bool
	if er := e.SchoolMilestoneEffects(load(), func(effect, arg, value int64) error {
		if effect == 1022 && arg == 1 && value == 100 {
			observed = true
		}
		return nil
	}); er != nil || !observed {
		t.Fatal("actual achievement effect", er)
	}
	clock.Add(1)
	seed(func(r *storage.Role) {
		r.Set(gameplay.Key(27112, 1), 100)
		r.Set(gameplay.Key(13005, 110198), int64(9007199254740991))
	})
	before, _ := json.Marshal(load())
	check("missionFight", map[string]any{"tidList": []any{102033}}, false)
	after, _ := json.Marshal(load())
	if string(before) != string(after) {
		t.Fatal("overflow did not roll back debate and reward")
	}
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		a.Close()
		c := open()
		defer c.Close()
		r, er := c.LoadOrCreate(account, init)
		if er != nil || gameplay.Get(r, 34112) != 1002 || gameplay.Get(r, gameplay.Key(7112, 2)) != 2 {
			t.Fatal("milestone reopen", er)
		}
	}
	if p := os.Getenv("SHIGUANG_SCHOOL_MILESTONE_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
