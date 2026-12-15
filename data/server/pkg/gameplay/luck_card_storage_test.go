package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestLuckCardConcurrentDrawTradeAwardRollbackReopen(t *testing.T) {
	e, _, a, b := luckFixture(t)
	suffix := fmt.Sprint(time.Now().UnixNano())
	a.Account += suffix
	b.Account += suffix
	a.ID += time.Now().UnixNano() % 1000000000
	b.ID = a.ID + 1
	w := LuckCardWorldInitial("luck-world-" + suffix)
	dir := t.TempDir()
	one, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	two := one
	cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if cfg != "" {
		one, err = storage.OpenConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		two, err = storage.OpenConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
	}
	makers := map[string]func() *storage.Role{a.Account: func() *storage.Role { return a }, b.Account: func() *storage.Role { return b }, w.Account: func() *storage.Role { return w }}
	var need, provide, sid int64
	_, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, acc := range []string{a.Account, b.Account} {
			if _, er := e.LuckCard(rs[w.Account], rs[acc], "enter", nil); er != nil {
				return er
			}
			for i := 0; i < 32; i++ {
				if _, er := e.LuckCard(rs[w.Account], rs[acc], "openFire", gameconfig.Row{"num": int64(1)}); er != nil {
					return er
				}
			}
		}
		state, er := e.luckWorld(rs[w.Account])
		if er != nil {
			return er
		}
		am, bm := state.Members[a.ID], state.Members[b.ID]
		for _, x := range luckCardIDs {
			if bm.Cards[x] < 1 {
				continue
			}
			for _, y := range luckCardIDs {
				if y != x && am.Cards[y] > 0 && x/10000 == y/10000 {
					need, provide = x, y
					break
				}
			}
			if need != 0 {
				break
			}
		}
		if need == 0 {
			return errors.New("real draws did not produce a trade pair")
		}
		_, er = e.LuckCard(rs[w.Account], rs[a.Account], "release", gameconfig.Row{"type": int64(2), "needCard": LuckCardPair{need, 1}, "provideCardList": []LuckCardPair{{provide, 1}}, "otherPlayerId": b.ID})
		if er != nil {
			return er
		}
		state, er = e.luckWorld(rs[w.Account])
		for id := range state.Offers {
			sid = id
		}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	tradeArgs := gameconfig.Row{"id": sid, "needCard": LuckCardPair{provide, 1}, "provideCard": LuckCardPair{need, 1}}
	mutate := func(acc string, seq int64, op string, args gameconfig.Row) func(map[string]*storage.Role) error {
		return func(rs map[string]*storage.Role) error {
			_, er := e.LimitedReceipt(rs[acc], nonce, seq, "luckCard."+op, args, func(c *storage.Role) (any, error) { return e.LuckCard(rs[w.Account], c, op, args) })
			return er
		}
	}
	parallel := func(fn func(map[string]*storage.Role) error) {
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				st := one
				if i%2 == 1 {
					st = two
				}
				_, er := st.TransactionMany(makers, fn)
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
	}
	current, err := one.TransactionMany(makers, func(rs map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	state, _ := e.luckWorld(current[w.Account])
	oldA, oldB := state.Members[a.ID].Cards[provide], state.Members[b.ID].Cards[need]
	trade := mutate(b.Account, 7, "exChange", tradeArgs)
	parallel(trade)
	current, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	state, _ = e.luckWorld(current[w.Account])
	if state.Members[a.ID].Cards[provide] != oldA-1 || state.Members[b.ID].Cards[need] != oldB-1 || state.Members[b.ID].TotalExchange != 1 {
		t.Fatal("trade duplicated")
	}
	parallel(mutate(a.Account, 8, "openFire", gameconfig.Row{"num": int64(1)}))
	parallel(mutate(b.Account, 9, "awardCard", gameconfig.Row{"id": provide}))
	current, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if Get(current[a.Account], Key(13005, 128001)) != 67 || Get(current[b.Account], Key(13005, 101000)) != 500+provide/10000 {
		t.Fatal("physical draw debit or reward duplicated")
	}
	_, err = one.TransactionMany(makers, mutate(b.Account, 9, "awardCard", gameconfig.Row{"id": need}))
	if !IsRefusal(err) {
		t.Fatal("changed fingerprint accepted", err)
	}
	before, _ := json.Marshal(current)
	_, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.LuckCard(rs[w.Account], rs[a.Account], "openFire", gameconfig.Row{"num": int64(1)}); er != nil {
			return er
		}
		return errors.New("abort draw")
	})
	if err == nil {
		t.Fatal("rollback missing")
	}
	third, err := storage.New(dir)
	if cfg != "" {
		third, err = storage.OpenConfig(cfg)
	}
	if err != nil {
		t.Fatal(err)
	}
	after, err := third.TransactionMany(makers, mutate(b.Account, 9, "awardCard", gameconfig.Row{"id": provide}))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(after)
	if string(raw) != string(before) {
		t.Fatal("rollback/reopen replay mismatch")
	}
	t.Log("real producer/draw cards -> reserved private trade;16 dual-store partial-inventory draw, trade and physical award retries each; fingerprint, rollback and third-store replay exact")
}
