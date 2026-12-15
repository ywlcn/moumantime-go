package progression

import (
	"encoding/json"
	"fmt"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sort"
	"sync"
	"testing"
	"time"
)

func localMultiplayerPerfSetup(t testing.TB, n int, evergrande bool) (*message.Registry, *message.Context, []*message.Session) {
	t.Helper()
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	ctx := &message.Context{Store: st, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792980300, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sessions := []*message.Session{}
	for i := 0; i < n; i++ {
		account := fmt.Sprintf("multiplayer-perf-%02d", i)
		r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = int64(96000 + i)
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 2066), 1)
			r.Set(gameplay.Key(2004, 6000), 1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	if evergrande {
		_, err = st.Transaction(unionAccount, func() *storage.Role {
			return &storage.Role{Account: unionAccount, ID: 9000000000003, Attributes: map[string]any{}}
		}, func(r *storage.Role) error {
			members := map[int64]gameplay.UnionMember{}
			for _, s := range sessions {
				members[s.RoleID] = gameplay.UnionMember{ID: s.RoleID, Account: s.Account, Job: 1}
			}
			u := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Members: members}}}
			raw, er := json.Marshal(u)
			r.Data = map[string]json.RawMessage{"unions": raw}
			return er
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range sessions {
		mod, op, args := "fourSea", "enterAct", any(map[string]any{"activityId": 866})
		if evergrande {
			mod, op, args = "evergrande", "enter", nil
		}
		out, er := reg.Dispatch(s, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: args})
		if er != nil || out.Response.Code != nil {
			t.Fatal("production setup", out.Response, er)
		}
	}
	return reg, ctx, sessions
}

func BenchmarkLocalMultiplayerRegistry(b *testing.B) {
	for _, evergrande := range []bool{false, true} {
		name := "FourSea"
		if evergrande {
			name = "Evergrande"
		}
		b.Run(name+"20", func(b *testing.B) {
			reg, _, sessions := localMultiplayerPerfSetup(b, 20, evergrande)
			mod, op, args := "fourSea", "enterAct", any(map[string]any{"activityId": 866})
			if evergrande {
				mod, op, args = "evergrande", "enter", nil
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out, err := reg.Dispatch(sessions[0], proto.Request{Sequence: int64(100000 + i), Module: mod, Operation: op, Data: args})
				if err != nil || out.Response.Code != nil {
					b.Fatal(out.Response, err)
				}
			}
		})
	}
}

func TestLocalFourSeaConcurrentProduction(t *testing.T) {
	const clients = 32
	const rounds = 4
	reg, ctx, sessions := localMultiplayerPerfSetup(t, clients, false)
	errors := make(chan error, clients)
	samples := make(chan time.Duration, clients*rounds*2)
	var wg sync.WaitGroup
	started := time.Now()
	for _, s := range sessions {
		wg.Add(1)
		go func(s *message.Session) {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				for j, op := range []string{"explore", "playerActionExplore"} {
					args := map[string]any{"activityId": 866, "useCnt": 0}
					if j == 1 {
						args = map[string]any{"activityId": 866, "action": 2}
					}
					begin := time.Now()
					out, err := reg.Dispatch(s, proto.Request{Sequence: int64(10 + i*2 + j), Module: "fourSea", Operation: op, Data: args})
					samples <- time.Since(begin)
					if err != nil || out.Response.Code != nil {
						errors <- fmt.Errorf("%s %s: %#v %v", s.Account, op, out.Response, err)
						return
					}
				}
			}
		}(s)
	}
	wg.Wait()
	close(errors)
	close(samples)
	for err := range errors {
		t.Error(err)
	}
	times := []time.Duration{}
	for d := range samples {
		times = append(times, d)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	if len(times) > 0 {
		t.Logf("clients=%d requests=%d elapsed=%s p50=%s p95=%s", clients, len(times), time.Since(started), times[len(times)/2], times[(len(times)-1)*95/100])
	}
	for _, s := range sessions {
		r, err := ctx.Store.LoadOrCreate(s.Account, func() *storage.Role { return nil })
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(r, gameplay.Key(13005, 125010)) != 30-rounds {
			t.Fatalf("%s wrong durable energy", s.Account)
		}
	}
}
