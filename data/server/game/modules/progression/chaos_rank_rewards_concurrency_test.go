package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestChaosRankRegistryConcurrentSettlement(t *testing.T) {
	f := newAstrologyFixture(t)
	begin := f.e.RankingActivityPeriod()
	f.now = time.Unix(begin+6*86400+1, 0)
	f.mutate(func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8022), 1); r.Set(1052, 999); return nil })
	_, err := f.store.Transaction(unionAccount, func() *storage.Role {
		return &storage.Role{ID: 99991, Account: unionAccount, Attributes: map[string]any{}}
	}, func(w *storage.Role) error {
		w.Data = map[string]json.RawMessage{}
		// Settled writer fixtures retain account identity independently of current guild.
		books := map[string]any{
			"chaos-journey:explore-rank:v1": gameplay.ChaosExploreRankBook{Period: begin, Frozen: true, Rows: map[int64]gameplay.ChaosExploreRankRow{f.s.RoleID: {Player: f.s.RoleID, Score: 30, Account: f.s.Account}}},
			"chaos-journey:final-rank:v1":   gameplay.ChaosFinalBook{Period: begin, Guilds: []gameplay.ChaosFinalRow{{ID: 42, Glory: 3000}}, Players: []gameplay.ChaosFinalRow{{ID: f.s.RoleID, Player: f.s.RoleID, Glory: 3000}}},
			"chaos-journey:city:v1":         gameplay.ChaosJourneyCityBook{Period: begin, Guilds: map[int64]*gameplay.ChaosJourneyCityGuild{42: {ID: 42, Members: map[int64]string{f.s.RoleID: f.s.Account}}}},
		}
		for key, book := range books {
			raw, e := json.Marshal(book)
			if e != nil {
				return e
			}
			w.Data[key] = raw
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerActivities(reg)
	frames := map[string]any{}
	call := func(kind int64, op string, seq int64) (message.Result, error) {
		field := "rankType"
		if op == "getRankReward" {
			field = "rankTid"
		}
		return reg.Dispatch(&message.Session{Authenticated: true, Account: f.s.Account, RoleID: f.s.RoleID}, proto.Request{Sequence: seq, Module: "activity", Operation: op, Data: map[string]any{"activityId": int64(818), field: kind}})
	}
	for _, kind := range []int64{2210, 2211, 2212} {
		state, e := call(kind, "rankState", 1)
		if e != nil || state.Response.Code != nil {
			t.Fatal(state, e)
		}
		frames[fmt.Sprint(kind)] = state.Response.Data
		var wg sync.WaitGroup
		results := make(chan message.Result, 8)
		errs := make(chan error, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				op := "getCommonRankReward"
				if i%2 == 0 {
					op = "getRankReward"
				}
				out, e := call(kind, op, int64(10+i))
				results <- out
				errs <- e
			}(i)
		}
		wg.Wait()
		close(results)
		close(errs)
		for e := range errs {
			if e != nil {
				t.Fatal(e)
			}
		}
		successes := 0
		for out := range results {
			if out.Response.Code == nil {
				successes++
				frames[fmt.Sprintf("%d-claim", kind)] = out.Response.Data
			}
		}
		if successes != 1 {
			t.Fatalf("kind %d concurrent successful grants=%d", kind, successes)
		}
	}
	f.store.Close()
	reopened, e := storage.New(f.dir)
	if e != nil {
		t.Fatal(e)
	}
	f.store = reopened
	ctx.Store = reopened
	for _, kind := range []int64{2210, 2211, 2212} {
		out, e := call(kind, "rankState", 80)
		if e != nil || out.Response.Code != nil || out.Response.Data.(map[string]any)["reward"] != true {
			t.Fatal("reopened claim state", kind, out, e)
		}
		out, e = call(kind, "getCommonRankReward", 81)
		if e != nil || out.Response.Code == nil {
			t.Fatal("reopened duplicate", kind, out, e)
		}
	}
	if path := os.Getenv("CHAOS_RANK_WIRE"); path != "" {
		raw, e := json.MarshalIndent(frames, "", "  ")
		if e == nil {
			e = os.WriteFile(path, raw, 0600)
		}
		if e != nil {
			t.Fatal(e)
		}
	}
}
