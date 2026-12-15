package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

func productionWriteSetup(t testing.TB) (*message.Context, *message.Registry, *message.Session, string) {
	t.Helper()
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	ctx := &message.Context{Store: st, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792980300, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	s := &message.Session{Account: "production-write", RoleID: 99001, Authenticated: true}
	if _, err = st.Transaction(s.Account, func() *storage.Role { return user.Initial(s.Account) }, func(r *storage.Role) error { r.ID = s.RoleID; return nil }); err != nil {
		t.Fatal(err)
	}
	for i := int64(1); i <= 3; i++ {
		out, err := reg.Dispatch(s, proto.Request{Sequence: i, Module: "build", Operation: "settleResInc"})
		if err != nil || out.Response.Code != nil {
			t.Fatal(out, err)
		}
	}
	return ctx, reg, s, dir
}

func BenchmarkProductionSettlementRegistry(b *testing.B) {
	_, reg, s, _ := productionWriteSetup(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := reg.Dispatch(s, proto.Request{Sequence: int64(i + 100), Module: "build", Operation: "settleResInc"})
		if err != nil || out.Response.Code != nil {
			b.Fatal(out, err)
		}
	}
}

func TestProductionSettlementNoopFile(t *testing.T) {
	_, reg, s, dir := productionWriteSetup(t)
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	stamp := time.Unix(1234567890, 0)
	if err = os.Chtimes(files[0], stamp, stamp); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		out, er := reg.Dispatch(s, proto.Request{Sequence: int64(100 + i), Module: "build", Operation: "settleResInc"})
		if er != nil || out.Response.Code != nil {
			t.Fatal(out, er)
		}
	}
	info, err := os.Stat(files[0])
	if err != nil || !info.ModTime().Equal(stamp) {
		t.Fatal("same-second production poll rewrote role", info, err)
	}
	t.Log("Full Registry: 10 same-second polls, zero role-file rewrites")
}

func TestProductionSettlementWriteEquivalence(t *testing.T) {
	ctx, reg, s, dir := productionWriteSetup(t)
	control, _, cs, _ := productionWriteSetup(t)
	now := int64(1792980300)
	ctx.Engine.Now = func() time.Time { return time.Unix(now, 0) }
	control.Engine.Now = ctx.Engine.Now
	seed, err := ctx.Store.Transaction(s.Account, func() *storage.Role { return nil }, func(r *storage.Role) error {
		r.Set(gameplay.Key(3020, 402), 1)
		r.Set(gameplay.Key(2020, 402), 1)
		r.Set(gameplay.Key(4020, 402), 10)
		r.Set(gameplay.Key(1012, 212), 1000)
		r.Set(gameplay.Key(2004, 961), 1)
		for _, b := range ctx.Engine.Config.Tables["Build"] {
			if b.N("type") == 3 && ctx.Engine.BuildLevel(b.N("tid"), 1) != nil {
				r.Set(gameplay.Key(3020, b.N("tid")), 1)
				r.Set(gameplay.Key(2020, b.N("tid")), 1)
			}
		}
		r.Set(gameplay.Key(13005, 100000), 100000)
		r.State["production:remainder:402"] = 987
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(seed)
	_, err = control.Store.Transaction(cs.Account, func() *storage.Role { return nil }, func(r *storage.Role) error { return json.Unmarshal(raw, r) })
	if err != nil {
		t.Fatal(err)
	}
	compare := func() {
		t.Helper()
		a, er := ctx.Store.LoadOrCreate(s.Account, func() *storage.Role { return nil })
		if er != nil {
			t.Fatal(er)
		}
		b, er := control.Store.LoadOrCreate(cs.Account, func() *storage.Role { return nil })
		if er != nil {
			t.Fatal(er)
		}
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		if string(x) != string(y) {
			t.Fatal("optimized settlement diverged from original durable state")
		}
	}
	for i, delta := range []int64{0, 0, 1, 2, 0, 15, 3600, 0} {
		now += delta
		out, er := reg.Dispatch(s, proto.Request{Sequence: int64(i + 10), Module: "build", Operation: "settleResInc"})
		if er != nil || out.Response.Code != nil {
			t.Fatal(out, er)
		}
		old, er := control.Mutate(cs, proto.Request{Sequence: int64(i + 10), Module: "control", Operation: "settle"}, func(r *storage.Role) (any, error) { return map[string]any{}, control.Engine.SettleProduction(r) })
		if er != nil || old.Response.Code != nil {
			t.Fatal(old, er)
		}
		compare()
		if i == 3 {
			// A real rate-changing economic operation still uses ordinary Mutate.
			for _, c := range []*message.Context{ctx, control} {
				out, er := c.Mutate(s, proto.Request{Module: "build", Operation: "worker-change"}, func(r *storage.Role) (any, error) {
					if er := c.Engine.SettleProduction(r); er != nil {
						return nil, er
					}
					if er := gameplay.Spend(r, 100001, 1); er != nil {
						return nil, er
					}
					return map[string]any{}, c.Engine.AdBless(r)
				})
				if er != nil || out.Response.Code != nil {
					t.Fatal(out, er)
				}
			}
			compare()
		}
	}
	// Same-account requests serialize under the production store lock. Fresh
	// sessions avoid testing the session receipt cache instead of persistence.
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			fresh := &message.Session{Account: s.Account, RoleID: s.RoleID, Authenticated: true}
			out, er := reg.Dispatch(fresh, proto.Request{Sequence: int64(100 + i), Module: "build", Operation: "settleResInc"})
			if er == nil && out.Response.Code != nil {
				er = fmt.Errorf("refusal %v", out.Response.Code)
			}
			errs <- er
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	compare()
	ctx.Store.Close()
	ctx.Store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ctx.Store.Close()
	s = &message.Session{Account: s.Account, RoleID: s.RoleID, Authenticated: true}
	out, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "build", Operation: "settleResInc"})
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	compare()
	t.Log("Original vs optimized complete role state equal: elapsed yield, fractional remainder, rate change/real spend, 16 concurrent sessions, Store reopen")
}
