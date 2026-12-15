package progression

import (
	"fmt"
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

// Real Registry and durable JSON Store, one session per worker; every player
// has a different team in the same server world. No state is injected for maps.
func westLandPerfSetup(tb testing.TB, workers int) (*message.Registry, []*message.Session, *storage.Store) {
	tb.Helper()
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		tb.Fatal(err)
	}
	s, err := storage.New(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(s.Close)
	ctx := &message.Context{Store: s, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792400000, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sessions := make([]*message.Session, workers)
	for i := range sessions {
		account := fmt.Sprintf("west-perf-%d", i)
		role, er := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(1061, 1); r.Set(gameplay.Key(2004, 8030), 1); return nil })
		if er != nil {
			tb.Fatal(er)
		}
		sessions[i] = &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
		for j, op := range []string{"enter", "teamCreate", "exploreEnter"} {
			args := map[string]any{"activityId": int64(867)}
			if op == "teamCreate" {
				args["teamName"] = fmt.Sprintf("使团%d", i)
			}
			out, er := reg.Dispatch(sessions[i], proto.Request{Sequence: int64(j + 1), Module: "teamWestLand", Operation: op, Data: args})
			if er != nil || out.Response.Code != nil {
				tb.Fatal(op, er, out.Response.Code)
			}
		}
	}
	return reg, sessions, s
}
func westLandPerfRequest(op string, seq int64) proto.Request {
	if op == "recover" {
		return proto.Request{Sequence: seq, Module: "item", Operation: "recoverItem", Data: map[string]any{"tid": int64(178002)}}
	}
	return proto.Request{Sequence: seq, Module: "teamWestLand", Operation: "chapterDetail", Data: map[string]any{"activityId": int64(867), "chapterId": int64(1)}}
}
func BenchmarkTeamWestLandRegistry(b *testing.B) {
	for _, op := range []string{"recover", "chapter"} {
		for _, workers := range []int{1, 8} {
			b.Run(fmt.Sprintf("%s/c%d", op, workers), func(b *testing.B) {
				reg, sessions, _ := westLandPerfSetup(b, workers)
				var next atomic.Int64
				var failures atomic.Int64
				b.ReportAllocs()
				b.ResetTimer()
				var wg sync.WaitGroup
				for _, session := range sessions {
					wg.Add(1)
					go func(s *message.Session) {
						defer wg.Done()
						for {
							n := next.Add(1)
							if n > int64(b.N) {
								return
							}
							out, err := reg.Dispatch(s, westLandPerfRequest(op, n+100))
							if err != nil || out.Response.Code != nil {
								failures.Add(1)
							}
						}
					}(session)
				}
				wg.Wait()
				b.StopTimer()
				if failures.Load() != 0 {
					b.Fatalf("%d failed requests", failures.Load())
				}
			})
		}
	}
}

func TestTeamWestLandConcurrentRegistryReads(t *testing.T) {
	reg, sessions, s := westLandPerfSetup(t, 32)
	var wg sync.WaitGroup
	errors := make(chan error, 32)
	for _, session := range sessions {
		wg.Add(1)
		go func(session *message.Session) {
			defer wg.Done()
			for i := 0; i < 8; i++ {
				op := "chapter"
				if i%2 == 0 {
					op = "recover"
				}
				out, err := reg.Dispatch(session, westLandPerfRequest(op, int64(100+i)))
				if err != nil {
					errors <- err
					return
				}
				if out.Response.Code != nil {
					errors <- fmt.Errorf("refusal %v", out.Response.Code)
					return
				}
			}
		}(session)
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	for _, session := range sessions {
		role, err := s.LoadOrCreate(session.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(role, gameplay.Key(13005, 178002)) != 20 {
			t.Fatal("cross-account energy changed")
		}
	}
}
