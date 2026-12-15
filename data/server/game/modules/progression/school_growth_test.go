package progression

import (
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
	"testing"
	"time"
)

func TestSchoolGrowthRealCostsConcurrentEffectsRollbackAndReopen(t *testing.T) {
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
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("school-growth-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 3101), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	registry := func(s *storage.Store) *message.Registry {
		r := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerSchoolGrowth(r)
		m.registerSchoolSeats(r)
		return r
	}
	ra, rb := registry(a), registry(b)
	load := func(s *storage.Store) *storage.Role {
		t.Helper()
		r, er := s.LoadOrCreate(account, initial)
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	seed := func(fn func(*storage.Role) error) {
		t.Helper()
		if _, er := a.Transaction(account, initial, fn); er != nil {
			t.Fatal(er)
		}
	}
	wires := map[string][]byte{}
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 43, Module: "school", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) message.Result {
		t.Helper()
		out, er := call(ra, op, data)
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, er)
		}
		if success {
			if _, exists := wires[op]; exists && len(out.Response.Changed) == 0 {
				return out
			}
			wires[op], er = msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
		}
		return out
	}
	check("unlock", map[string]any{"tid": int64(701)}, false)
	check("unlock", map[string]any{"tid": int64(702)}, true)
	check("unlock", map[string]any{"tid": int64(702)}, true)
	if gameplay.Get(load(a), gameplay.Key(2112, 702)) != 1 || gameplay.Get(load(a), gameplay.Key(3112, 1011)) != 1 {
		t.Fatal("school unlock did not create real initial levels")
	}
	seed(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110198), int64(20)); return nil })
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out, er := call(reg, "childLvUp", map[string]any{"childTid": int64(1011)})
			results <- er == nil && out.Response.Code == nil
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for ok := range results {
		if ok {
			wins++
		}
	}
	if wins != 1 || gameplay.Get(load(b), gameplay.Key(3112, 1011)) != 2 || gameplay.Get(load(a), gameplay.Key(13005, 110198)) != 0 {
		t.Fatal("school child debit raced", wins)
	}
	check("childLvUpOneKey", map[string]any{"tid": int64(702)}, false)
	seed(func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 110198), int64(100000))
		r.Set(gameplay.Key(1096, 3), e.Sec()+600)
		return nil
	})
	before, _ := json.Marshal(load(a))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if er := e.SchoolChildUpgrade(r, 702, true); er != nil {
			return er
		}
		return errors.New("injected child batch abort")
	})
	after, _ := json.Marshal(load(b))
	if err == nil || string(before) != string(after) {
		t.Fatal("school one-key rollback leaked")
	}
	check("childLvUp", map[string]any{"childTid": int64(1011)}, true)
	check("childLvUpOneKey", map[string]any{"tid": int64(702)}, true)
	check("childLvUpOneKey", map[string]any{"tid": int64(702)}, false)
	check("stepUp", map[string]any{"tid": int64(702)}, true)
	if gameplay.Get(load(a), gameplay.Key(2112, 702)) != 2 {
		t.Fatal("school real step did not advance")
	}
	before, _ = json.Marshal(load(a))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if er := e.SchoolStarUp(r); er != nil {
			return er
		}
		return errors.New("injected school star abort")
	})
	after, _ = json.Marshal(load(b))
	if err == nil || string(before) != string(after) {
		t.Fatal("school star rollback leaked")
	}
	check("starUp", nil, true)
	check("starUp", nil, false)
	check("seatUnlock", map[string]any{"tid": int64(1011)}, true)
	school := cfg.Get("School", 702)
	teacher := gameconfig.Number(school.A("giants")[0])
	second := gameconfig.Number(school.A("giants")[1])
	var invalid int64
	for _, g := range cfg.Tables["Giant"] {
		match := false
		for _, a := range g.A("school_trends") {
			for _, b := range school.A("school_trends") {
				if gameconfig.Number(a) == gameconfig.Number(b) {
					match = true
				}
			}
		}
		for _, raw := range school.A("giants") {
			if g.N("tid") == gameconfig.Number(raw) {
				match = true
			}
		}
		if !match {
			invalid = g.N("tid")
			break
		}
	}
	seed(func(r *storage.Role) error {
		for _, id := range []int64{teacher, second, invalid} {
			r.Set(gameplay.Key(1022, id), true)
		}
		return nil
	})
	check("appoint", map[string]any{"giantTid": invalid, "schoolTid": int64(702)}, false)
	check("appoint", map[string]any{"giantTid": teacher, "schoolTid": int64(702)}, true)
	check("appoint", map[string]any{"giantTid": second, "schoolTid": int64(702)}, false)
	effects := map[int64]int64{}
	if er := e.SchoolGrowthEffects(load(a), func(id, arg, value int64) error {
		if id == 3102 || id == 3104 {
			if arg != 702 {
				return errors.New("teacher effect lost exact school context")
			}
			effects[id] += value
		}
		return nil
	}); er != nil || effects[3102] <= 0 || effects[3102] != effects[3104] {
		t.Fatal("teacher effects missing", effects, er)
	}
	check("appoint", map[string]any{"giantTid": teacher}, true)
	check("appoint", map[string]any{"giantTid": second, "schoolTid": int64(702)}, true)
	reopened := open()
	defer reopened.Close()
	last := load(reopened)
	if gameplay.Get(last, 6112) != 1 || gameplay.Get(last, gameplay.Key(2112, 702)) != 2 || gameplay.Get(last, gameplay.Key(5112, second)) != 702 {
		t.Fatal("school growth lost on reopen")
	}
	if p := os.Getenv("SHIGUANG_SCHOOL_GROWTH_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
