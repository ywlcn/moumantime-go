package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func budoGuessFixture(e *Engine, account string) (*storage.Role, *storage.Role) {
	a := &storage.Role{ID: 1, Account: account, Attributes: map[string]any{}}
	a.Set(Key(2004, 5070), 1)
	w := &storage.Role{ID: 999, Account: account + "/world"}
	ledger := BudoGuessSettlements{Begin: e.Sec() - 100, End: e.Sec() + 100, Session: 1, Rounds: map[string]*BudoGuessRound{"1/2": {Stage: 1, Round: 2, SettledAt: e.Sec() - 10, ClaimBegin: e.Sec() - 5, ClaimEnd: e.Sec() + 50, Players: map[int64]*BudoGuessEntitlement{1: {Account: account, RightNum: 2, Rewards: []BudoGuessRewardItem{{Item: 100001, Count: 7}}}}}}}
	if err := writePrivate(w, BudoGuessSettlementKey, ledger); err != nil {
		panic(err)
	}
	return a, w
}

func TestBudoGuessAuthoritativeClaim(t *testing.T) {
	e := teamPveTestEngine(t)
	for _, name := range []string{"missing", "wrong-account", "unsettled", "expired", "invalid-item", "locked", "success"} {
		t.Run(name, func(t *testing.T) {
			a, w := budoGuessFixture(e, "budo-unit")
			ledger, _ := readPrivate[BudoGuessSettlements](w, BudoGuessSettlementKey)
			switch name {
			case "missing":
				ledger = BudoGuessSettlements{}
			case "wrong-account":
				ledger.Rounds["1/2"].Players[1].Account = "other"
			case "unsettled":
				ledger.Rounds["1/2"].SettledAt = e.Sec() + 1
			case "expired":
				ledger.Rounds["1/2"].ClaimEnd = e.Sec()
			case "invalid-item":
				ledger.Rounds["1/2"].Players[1].Rewards = append(ledger.Rounds["1/2"].Players[1].Rewards, BudoGuessRewardItem{Item: 999999999, Count: 1})
			case "locked":
				a.Set(Key(2004, 5070), 0)
			}
			if err := writePrivate(w, BudoGuessSettlementKey, ledger); err != nil {
				t.Fatal(err)
			}
			out, err := e.BudoGuessReward(w, a, 864, 1, 2)
			if name != "success" {
				if !IsRefusal(err) || Get(a, Key(13005, 100001)) != 0 {
					t.Fatal("refusal changed assets", err)
				}
				return
			}
			if err != nil || Get(a, Key(13005, 100001)) != 7 {
				t.Fatal(out, err)
			}
			b, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			if path := os.Getenv("BUDO_GUESS_FIXTURE_OUT"); path != "" {
				if err = os.WriteFile(path, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = e.BudoGuessReward(w, a, 864, 1, 2); !IsRefusal(err) || Get(a, Key(13005, 100001)) != 7 {
				t.Fatal("duplicate claim", err)
			}
		})
	}
}

func TestBudoGuessMySQLConcurrentClaimRollback(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL config not supplied")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("read isolated config")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing non-isolated database")
	}
	e := teamPveTestEngine(t)
	account := fmt.Sprintf("stage2-c-budo-%d", time.Now().UnixNano())
	_, w := budoGuessFixture(e, account)
	initial := map[string]func() *storage.Role{account: func() *storage.Role { a, _ := budoGuessFixture(e, account); return a }, w.Account: func() *storage.Role { _, world := budoGuessFixture(e, account); return world }}
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s2, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	call := func(store *storage.Store, rollback bool) error {
		_, er := store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			_, er := e.BudoGuessReward(rs[w.Account], rs[account], 864, 1, 2)
			if er == nil && rollback {
				return errors.New("injected failure after award")
			}
			return er
		})
		return er
	}
	if err = call(s, true); err == nil {
		t.Fatal("missing injected error")
	}
	current, err := s2.LoadOrCreate(account, initial[account])
	if err != nil || Get(current, Key(13005, 100001)) != 0 {
		t.Fatal("rollback leaked reward", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			if i%2 != 0 {
				store = s2
			}
			results <- call(store, false)
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for er := range results {
		if er == nil {
			success++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if success != 1 {
		t.Fatal("successful claims", success)
	}
	reopened, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	current, err = reopened.LoadOrCreate(account, initial[account])
	if err != nil || Get(current, Key(13005, 100001)) != 7 {
		t.Fatal("persisted award", err)
	}
	if err = call(reopened, false); !IsRefusal(err) {
		t.Fatal("reopened duplicate", err)
	}
}
