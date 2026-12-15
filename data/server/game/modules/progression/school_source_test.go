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
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchoolSourceActualQueuesClaimsCardsAdsAndReopen(t *testing.T) {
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
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(1800000000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(clock.Load(), 0) }}
	account := fmt.Sprintf("school-source-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 3101), true)
		r.Set(gameplay.Key(1112, 701), true)
		r.Set(gameplay.Key(1112, 702), true)
		r.Set(gameplay.Key(13005, 110200), 3)
		r.Set(gameplay.Key(1022, 102033), 1)
		r.Set(gameplay.Key(26112, 1), true)
		if err := e.SchoolGrowthSync(r); err != nil {
			return err
		}
		return e.SchoolProductionSync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	sess := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	registry := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerSchoolSource(reg)
		return reg
	}
	ra, rb := registry(a), registry(b)
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(sess, proto.Request{Sequence: 78, Module: "school", Operation: op, Data: data})
	}
	wires := map[string][]byte{}
	initialAttrs := []any{}
	for key, value := range r.Attributes {
		id, er := strconv.ParseInt(key, 10, 64)
		if er != nil {
			t.Fatal(er)
		}
		initialAttrs = append(initialAttrs, id, value)
	}
	wires["bootstrap"], err = msgpack.Marshal(proto.Response{Sequence: 77, Changed: initialAttrs})
	if err != nil {
		t.Fatal(err)
	}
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
	load := func(s *storage.Store) *storage.Role {
		t.Helper()
		p, er := s.LoadOrCreate(account, initial)
		if er != nil {
			t.Fatal(er)
		}
		return p
	}
	check("settle", nil, false)
	check("autoSummon", nil, false)
	var successes atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg, "normalSummon", nil)
			if er != nil {
				t.Error(er)
			} else if out.Response.Code == nil {
				successes.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if successes.Load() != 6 || gameplay.Get(load(b), 23112) != 6 || gameplay.Get(load(a), 25112) != 6 {
		t.Fatal("road bucket concurrency", successes.Load())
	}
	clock.Add(2)
	check("normalSummon", nil, true)
	check("normalSummon", map[string]any{"count": 99}, false)
	clock.Add(59)
	first := check("settle", nil, true).Response.Data.(gameplay.SchoolHarvest)
	if len(first.SchoolInfoL) != 1 || first.SchoolInfoL[0].Tid != 702 || first.SchoolInfoL[0].Count != 1 || first.Money <= 0 {
		t.Fatal("actual graduation", first)
	}
	var officers int64
	for _, v := range first.OfficerInfoL {
		officers += v.Count
	}
	if officers != 1 {
		t.Fatal(first)
	}
	if len(first.PrestigeInfoL) != 1 || first.PrestigeInfoL[0].Tid != 102033 || first.PrestigeInfoL[0].Count != 100 {
		t.Fatal("real matching giant prestige", first)
	}
	var officerEffect bool
	if er := e.SchoolGrowthEffects(load(a), func(effect, arg, value int64) error {
		if effect == cfg.Constants.N("SCHOOL_OFFICER_EFFECT") && value > 0 {
			officerEffect = true
		}
		return nil
	}); er != nil || !officerEffect {
		t.Fatal("actual officer production effect", er)
	}
	check("settle", nil, false)
	clock.Add(5)
	check("autoSummon", nil, true)
	check("autoSummon", nil, false)
	if gameplay.Get(load(a), 24112) != 1 {
		t.Fatal("native configured auto batch")
	}
	before := gameplay.Get(load(a), gameplay.Key(13005, 110200))
	accelerated := check("itemSettle", map[string]any{"count": 2}, true).Response.Data.(gameplay.SchoolHarvest)
	if accelerated.Money <= 0 || len(accelerated.SchoolInfoL) == 0 || gameplay.Get(load(b), gameplay.Key(13005, 110200)) != before-2 || gameplay.Get(load(a), 22112) != 2 {
		t.Fatal("card conservation", accelerated)
	}
	check("itemSettle", map[string]any{"count": 2}, false)
	clock.Add(60)
	successes.Store(0)
	start = make(chan struct{})
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg, "settle", nil)
			if er != nil {
				t.Error(er)
			} else if out.Response.Code == nil {
				successes.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("concurrent claim issued duplicates", successes.Load())
	}
	check("gainAdAward", nil, true)
	check("watchAllAd", nil, true)
	check("gainAdAward", nil, false)
	if gameplay.Get(load(b), 31112) != 3 || gameplay.Get(load(a), gameplay.Key(13005, 110200)) != 16 {
		t.Fatal("bounded daily configured cards")
	}
	// A real Store rollback must discard money, completed students, and all reward ledgers together.
	snapshot, _ := json.Marshal(load(a))
	sentinel := errors.New("school-source-rollback")
	_, err = a.Transaction(account, initial, func(p *storage.Role) error {
		if _, er := e.SchoolItemSettle(p, 2); er != nil {
			return er
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	after, _ := json.Marshal(load(b))
	if string(snapshot) != string(after) {
		t.Fatal("school rollback changed role")
	}
	clock.Add(86400)
	check("gainAdAward", nil, true)
	if gameplay.Get(load(a), 31112) != 1 {
		t.Fatal("daily reset")
	}
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		a.Close()
		c := open()
		defer c.Close()
		if gameplay.Get(load(c), 22112) != 2 || gameplay.Get(load(c), 23112) != 7 {
			t.Fatal("reopen lost school state")
		}
	}
	if p := os.Getenv("SHIGUANG_SCHOOL_SOURCE_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
