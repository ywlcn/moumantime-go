package progression

import (
	"encoding/json"
	"fmt"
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

func TestSageRecordRealGrantConcurrentAndReopen(t *testing.T) { testSageRecord(t, false) }
func TestSageRecordOfficialHandlers(t *testing.T)             { testSageRecord(t, true) }
func testSageRecord(t *testing.T, formal bool) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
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
	stamp := time.Now().UnixNano()
	serverID := stamp%800000000 + 100000000
	acc := fmt.Sprintf("sage-record-%d", stamp)
	actor, err := a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		r.Set(1061, serverID)
		r.Set(gameplay.Key(2004, 931), true)
		r.Set(gameplay.Key(13005, 101000), 0)
		r.Set(gameplay.Key(13005, 110220), 0)
		return e.Grant(r, gameplay.NewAward(), 113101, 2)
	})
	if err != nil {
		t.Fatal(err)
	}
	foreign := acc + "-foreign"
	_, err = a.Transaction(foreign, func() *storage.Role { return user.Initial(foreign) }, func(r *storage.Role) error {
		r.Set(1061, serverID+1000000000)
		return e.Grant(r, gameplay.NewAward(), 113101, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		r := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		if formal {
			m.RegisterHandlers(r)
		} else {
			m.registerSageRecord(r)
		}
		return r
	}
	ra, rb := mk(a), mk(b)
	session := &message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}
	call := func(reg *message.Registry, op string, data any) message.Result {
		out, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "sageRecord", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	must := func(op string, data any) any {
		out := call(ra, op, data)
		if out.Response.Code != nil {
			t.Fatalf("%s %v", op, out.Response.Code)
		}
		return out.Response.Data
	}
	run := func(op string, data any) any {
		var wg sync.WaitGroup
		var n atomic.Int64
		var mu sync.Mutex
		var result any
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				reg := ra
				if i%2 == 1 {
					reg = rb
				}
				out := call(reg, op, data)
				if out.Response.Code == nil {
					n.Add(1)
					mu.Lock()
					result = out.Response.Data
					mu.Unlock()
				}
			}(i)
		}
		wg.Wait()
		if n.Load() != 1 {
			t.Fatalf("%s successes %d", op, n.Load())
		}
		return result
	}
	one := must("getGainTitleInfo", map[string]any{"tid": 1})
	all := must("getGainTitleInfos", nil)
	public := must("getSageRecord", map[string]any{"tid": 1, "count": 200})
	roles := must("getSageRoleRecord", map[string]any{"params": []any{1, 2}})
	if len(one.([]gameplay.SageTitleAcquisition)) != 2 || len(public.([]any)) != 2 {
		t.Fatal("actual count or foreign server filter")
	}
	if roles.(map[string]any)["rids"].([]int64)[0] != actor.ID || roles.(map[string]any)["rids"].([]int64)[1] != 0 {
		t.Fatal("unearned or invented sage role")
	}
	if call(ra, "gainHonorAchieve", map[string]any{"tid": 1}).Response.Code == nil {
		t.Fatal("incomplete honour accepted")
	}
	daily := run("dailyLike", nil)
	newLike := run("newLike", map[string]any{"tid": 1})
	titleAward := run("titleRewardReceive", map[string]any{"tid": 1})
	_, err = a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		for id := int64(113102); id <= 113105; id++ {
			if er := e.GrantSageTitle(r, gameplay.NewAward(), id, 1, 122); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	honour := run("gainHonorAchieve", map[string]any{"tid": 1})
	saved, err := b.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil || gameplay.Get(saved, gameplay.Key(13005, 101000)) != 80 || gameplay.Get(saved, gameplay.Key(13005, 110220)) != 700 {
		t.Fatal("actual rewards once", err)
	}
	if p := os.Getenv("SHIGUANG_SAGE_RECORD_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"one": one, "all": all, "public": public, "roles": roles, "daily": daily, "newLike": newLike, "titleAward": titleAward, "honour": honour}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	if a == b {
		a.Close()
	}
	c := open()
	defer c.Close()
	rc := mk(c)
	for _, op := range []string{"dailyLike", "newLike", "titleRewardReceive", "gainHonorAchieve"} {
		var data any
		if op != "dailyLike" {
			data = map[string]any{"tid": 1}
		}
		if call(rc, op, data).Response.Code == nil {
			t.Fatal("reopened duplicate", op)
		}
	}
	now = now.Add(72 * time.Hour)
	if call(rc, "newLike", map[string]any{"tid": 1}).Response.Code == nil {
		t.Fatal("strict cooldown boundary accepted")
	}
	now = now.Add(time.Second)
	_, err = c.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error { return e.GrantSageTitle(r, gameplay.NewAward(), 113101, 1, 122) })
	if err != nil {
		t.Fatal(err)
	}
	if call(rc, "newLike", map[string]any{"tid": 1}).Response.Code != nil {
		t.Fatal("actual later acquisition not eligible")
	}
}
