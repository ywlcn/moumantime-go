package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestYanFireRankingCombatDailyAndPrizes(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 20, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, err = storage.OpenConfig(c)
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
	prefix := fmt.Sprintf("yan-ranking-%d", time.Now().UnixNano())
	world := prefix + "world"
	accounts := map[int64]string{101: prefix + "leader", 202: prefix + "member", 303: prefix + "enemy"}
	initial := map[string]func() *storage.Role{}
	giant := int64(0)
	for _, r := range cfg.Tables["Giant"] {
		if r.N("soldier_type") == 1 && (giant == 0 || r.N("tid") < giant) {
			giant = r.N("tid")
		}
	}
	for id, account := range accounts {
		id, account := id, account
		initial[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 5038), 1)
			r.Set(Key(1022, giant), 1)
			r.Set(Key(52099, giant), 100000000)
			return r
		}
	}
	initial[world] = func() *storage.Role {
		r := &storage.Role{ID: 9000, Account: world, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Leader: 101, Name: "A", Members: map[int64]UnionMember{101: {ID: 101, Account: accounts[101], Job: 1}, 202: {ID: 202, Account: accounts[202], Job: 4}}}, 303: {ID: 303, Leader: 303, Name: "B", Members: map[int64]UnionMember{303: {ID: 303, Account: accounts[303], Job: 1}}}}})
		return r
	}
	battle := func(op string, args YanFireBattleArgs) {
		t.Helper()
		args.ActivityID = 813
		_, err := a.TransactionMany(initial, func(r map[string]*storage.Role) error {
			_, err := e.YanFireBattleCommand(r[world], r[accounts[101]], op, args)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	battle("enter", YanFireBattleArgs{})
	battle("summon", YanFireBattleArgs{Summons: map[int64]int64{1: 1000}})
	battle("move", YanFireBattleArgs{SoldierType: 1, Path: []int64{1075, 1074, 1070}})
	now = now.Add(62 * time.Second)
	battle("ping", YanFireBattleArgs{})

	_, err = a.TransactionMany(initial, func(r map[string]*storage.Role) error {
		day, err := e.YanFireScoreboardCommand(r[world], r[accounts[101]], "getDayScore", 813, 1, 0, 0, map[int64]string{101: "actual leader"})
		if err != nil {
			return err
		}
		days := day.(map[string]any)["scoreList"].([]int64)
		if days[0] != 200000 || days[1] != 0 {
			t.Fatalf("daily scores do not match actual combat %v", days)
		}
		tile, err := e.YanFireScoreboardCommand(r[world], r[accounts[101]], "getTileScoreRank", 813, 0, 0, 1070, nil)
		if err != nil {
			return err
		}
		if tile.(map[string]any)["myRank"] != int64(1) {
			t.Fatal("missing actual tile rank")
		}
		camp, err := e.YanFireScoreboardCommand(r[world], r[accounts[101]], "getCampRank", 813, 0, 1, 0, nil)
		if err != nil {
			return err
		}
		if camp.(map[string]any)["score"] != int64(200000) {
			t.Fatal("daily camp score incorrect")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	period, _, _ := e.activityPeriod()
	now = time.Unix(period+107*3600, 0)
	call := func(s *storage.Store, id int64, op string, args YanFireSettlementArgs) (any, error) {
		args.ActivityID = 813
		var out any
		_, err := s.TransactionMany(initial, func(r map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireSettlementCommand(r[world], r[accounts[id]], op, args)
			return err
		})
		return out, err
	}
	must := func(id int64, op string, args YanFireSettlementArgs) any {
		t.Helper()
		out, err := call(a, id, op, args)
		if err != nil {
			t.Fatal(op, err)
		}
		return out
	}
	jobs := must(101, "getJobList", YanFireSettlementArgs{}).(map[string]any)["jobList"].([]any)
	if len(jobs) != 1 || jobs[0].(map[string]any)["roleId"] != int64(101) {
		t.Fatal("real combat failed to produce champion", jobs)
	}
	if _, err := call(a, 202, "appointJob", YanFireSettlementArgs{Job: 2, RoleID: 202}); !IsRefusal(err) {
		t.Fatal("nonchampion appointed")
	}
	rollback := errors.New("forced rollback")
	_, err = a.TransactionMany(initial, func(r map[string]*storage.Role) error {
		if _, err := e.YanFireSettlementCommand(r[world], r[accounts[101]], "appointJob", YanFireSettlementArgs{ActivityID: 813, Job: 2, RoleID: 202}); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if _, err := call(a, 202, "getLittleReward", YanFireSettlementArgs{}); !IsRefusal(err) {
		t.Fatal("rolled back office paid")
	}
	must(101, "appointJob", YanFireSettlementArgs{Job: 2, RoleID: 202})
	must(101, "appointJob", YanFireSettlementArgs{Job: 6, RoleID: 303})
	concurrent := func(id int64, op string) {
		t.Helper()
		var wg sync.WaitGroup
		var mu sync.Mutex
		success := 0
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := a
				if i%2 == 1 {
					s = b
				}
				_, err := call(s, id, op, YanFireSettlementArgs{})
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					success++
				} else if !IsRefusal(err) {
					t.Error(err)
				}
			}(i)
		}
		wg.Wait()
		if success != 1 {
			t.Fatalf("%s committed %d times", op, success)
		}
	}
	concurrent(202, "getLittleReward")
	concurrent(202, "worship")
	concurrent(202, "normalWorship")
	concurrent(101, "collectReward")
	reopened := open()
	defer reopened.Close()
	if _, err := call(reopened, 202, "getLittleReward", YanFireSettlementArgs{}); !IsRefusal(err) {
		t.Fatal("reopen duplicate office payout")
	}
	rows, err := reopened.TransactionMany(initial, func(r map[string]*storage.Role) error {
		w, err := readPrivate[*YanFireSettlement](r[world], yanFireSettlementKey)
		if err != nil {
			return err
		}
		if w.Champion != 101 || w.Tribute != 0 || !w.ClaimedRoles[202] || w.Scores[101] == 0 {
			return errors.New("missing persisted earned ledger")
		}
		out := map[string]any{}
		if err = e.YanFireSettlementPlayerData(r[world], r[accounts[202]], out); err != nil {
			return err
		}
		if out["canWorship"] != false {
			return errors.New("claimed normal worship still available")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if Get(rows[accounts[202]], Key(13005, 101000)) != 12 || Get(rows[accounts[101]], Key(13005, 101000)) != 1 {
		t.Fatal("earned settlement amounts incorrect")
	}
	rankCall := func(store *storage.Store, id, kind int64, op string) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(r map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireActivityRank(r[world], r[accounts[id]], op, 813, kind)
			return err
		})
		return out, err
	}
	_, err = a.TransactionMany(initial, func(r map[string]*storage.Role) error {
		if _, err := e.YanFireActivityRank(r[world], r[accounts[101]], "getRankReward", 813, 1601); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	for _, kind := range []int64{1601, 1602, 1603} {
		view, err := rankCall(a, 101, kind, "rankState")
		if err != nil {
			t.Fatal(err)
		}
		if view.(map[string]any)["myRank"] != int64(1) || view.(map[string]any)["reward"] != false {
			t.Fatal("rank state missing earned eligibility", view)
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		success := 0
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				store, op := a, "getRankReward"
				if i%2 == 1 {
					store, op = b, "getCommonRankReward"
				}
				_, err := rankCall(store, 101, kind, op)
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					success++
				} else if !IsRefusal(err) {
					t.Error(err)
				}
			}(i)
		}
		wg.Wait()
		if success != 1 {
			t.Fatalf("rank %d paid %d times", kind, success)
		}
		if _, err = rankCall(reopened, 101, kind, "getCommonRankReward"); !IsRefusal(err) {
			t.Fatal("reopen lost rank receipt")
		}
	}
	if _, err = rankCall(a, 303, 1603, "getRankReward"); !IsRefusal(err) {
		t.Fatal("zero merit camp got prize")
	}
	now = time.Unix(period+7*86400+107*3600, 0)
	v, err := rankCall(a, 101, 1601, "rankState")
	if err != nil {
		t.Fatal(err)
	}
	if v.(map[string]any)["myRank"] != int64(0) {
		t.Fatal("previous week rank leaked")
	}
	if _, err = rankCall(a, 101, 1601, "getRankReward"); !IsRefusal(err) {
		t.Fatal("new week minted prize without combat")
	}
}
