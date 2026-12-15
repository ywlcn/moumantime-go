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
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchoolButlerRealEntitlementBatchCostsAndTutorialHarvest(t *testing.T) {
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
	account := fmt.Sprintf("school-butler-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 3101), true)
		r.Set(36112, (clock.Load()+28800)/86400-9)
		r.Set(6112, 12)
		r.Set(34112, 6005)
		r.Set(gameplay.Key(27112, 1), 4000000)
		r.Set(gameplay.Key(1022, 102033), 1)
		r.Set(gameplay.Key(13005, 110198), 1000000000)
		for _, s := range cfg.Tables["School"] {
			r.Set(gameplay.Key(1112, s.N("tid")), true)
			r.Set(gameplay.Key(2112, s.N("tid")), 12)
		}
		if er := e.SchoolGrowthSync(r); er != nil {
			return er
		}
		for _, c := range cfg.Tables["SchoolChild"] {
			var step gameconfig.Row
			for _, s := range cfg.Tables["SchoolStep"] {
				if s.N("school") == c.N("school") && s.N("step_lv") == 12 {
					step = s
					break
				}
			}
			index := 0
			for _, other := range cfg.Tables["SchoolChild"] {
				if other.N("school") == c.N("school") {
					if other.N("tid") == c.N("tid") {
						break
					}
					index++
				}
			}
			r.Set(gameplay.Key(3112, c.N("tid")), gameconfig.Number(step.A("lv_max_list")[index]))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	registry := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerSchoolButler(reg)
		return reg
	}
	ra, rb := registry(a), registry(b)
	call := func(reg *message.Registry, op string) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 93, Module: "school", Operation: op})
	}
	wires := map[string][]byte{}
	check := func(op string, want bool) message.Result {
		t.Helper()
		out, er := call(ra, op)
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
	check("butlerSchoolStarAuto", false)
	if _, er := a.Transaction(account, initial, e.StartAssistantTrial); er != nil {
		t.Fatal(er)
	}
	stars := check("butlerSchoolStarAuto", true).Response.Data.(gameplay.SchoolStarChange)
	if stars.FromStar != 12 || stars.ToStar != 13 {
		t.Fatal(stars)
	}
	check("butlerSchoolStarAuto", false)
	before, er := a.LoadOrCreate(account, initial)
	if er != nil {
		t.Fatal(er)
	}
	money := gameplay.Get(before, gameplay.Key(13005, 110198))
	buildings := check("butlerAutoUpgradeBuildings", true).Response.Data.([]gameplay.SchoolStepChange)
	if len(buildings) == 0 {
		t.Fatal("no real building step changes")
	}
	after, er := b.LoadOrCreate(account, initial)
	if er != nil {
		t.Fatal(er)
	}
	if gameplay.Get(after, gameplay.Key(13005, 110198)) >= money {
		t.Fatal("batch did not pay actual costs")
	}
	var wins atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	var result message.Result
	var resultMu sync.Mutex
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg, "butlerMissionAutoFight")
			if er != nil {
				t.Error(er)
			} else if out.Response.Code == nil {
				wins.Add(1)
				resultMu.Lock()
				result = out
				resultMu.Unlock()
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("daily batch duplicate", wins.Load())
	}
	mission := result.Response.Data.(gameplay.SchoolMissionChange)
	if mission.FromNextMission != 6006 || mission.ToNextMission <= 6006 || len(mission.AwardData) == 0 {
		t.Fatal(mission)
	}
	wires["butlerMissionAutoFight"], err = msgpack.Marshal(result.Response)
	if err != nil {
		t.Fatal(err)
	}
	check("butlerMissionAutoFight", false)
	// Separate actual task fixture proves configured tutorial7 creates a single
	// pending source and only claiming it increments the next task's counter.
	tutorial := fmt.Sprintf("school-tutorial-%d", time.Now().UnixNano())
	initTutorial := func() *storage.Role { return user.Initial(tutorial) }
	tr, er := a.Transaction(tutorial, initTutorial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 3101), true)
		r.Set(gameplay.Key(1112, 702), true)
		r.Set(10112, 7)
		r.Set(11112, 0)
		r.Set(23112, 2)
		return e.SchoolGrowthSync(r)
	})
	if er != nil {
		t.Fatal(er)
	}
	ts := &message.Session{Account: tutorial, RoleID: tr.ID, Authenticated: true}
	reg := message.NewRegistry()
	mod := &Module{Context: &message.Context{Store: a, Engine: e, Initialize: user.Initial}}
	mod.registerSchoolSeats(reg)
	mod.registerSchoolSource(reg)
	taskCall := func(op string, want bool) message.Result {
		t.Helper()
		out, er := reg.Dispatch(ts, proto.Request{Sequence: 94, Module: "school", Operation: op})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatal(op, out.Response.Code, er)
		}
		if want {
			wires["tutorial_"+op], er = msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
		}
		return out
	}
	taskCall("finishTask", true)
	pending, er := a.LoadOrCreate(tutorial, initTutorial)
	if er != nil {
		t.Fatal(er)
	}
	if gameplay.Get(pending, 10112) != 8 || gameplay.Get(pending, gameplay.Key(21112, 702)) != 0 {
		t.Fatal("tutorial next task baseline", gameplay.Get(pending, 10112))
	}
	taskCall("finishTask", false)
	harvest := taskCall("settle", true).Response.Data.(gameplay.SchoolHarvest)
	if harvest.Money != 3000 || len(harvest.SchoolInfoL) != 1 || harvest.SchoolInfoL[0].Count != 4 {
		t.Fatal("configured tutorial harvest", harvest)
	}
	taskCall("settle", false)
	taskCall("finishTask", true)
	if _, er = a.Transaction(tutorial, initTutorial, func(r *storage.Role) error { return e.SchoolTaskHarvest(r, 7) }); er != nil {
		t.Fatal(er)
	}
	taskCall("settle", false)
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		a.Close()
		c := open()
		defer c.Close()
		r, er := c.LoadOrCreate(account, initial)
		if er != nil || gameplay.Get(r, 6112) != 13 || gameplay.Get(r, gameplay.Key(23161, 28)) != clock.Load() {
			t.Fatal("butler reopen", er)
		}
	}
	if p := os.Getenv("SHIGUANG_SCHOOL_BUTLER_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
