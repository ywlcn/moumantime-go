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

func TestLoveForeverConcurrentTransferRollbackReopen(t *testing.T) {
	e, _, roles := loveFixture(t)
	a, b := roles[0], roles[1]
	suffix := fmt.Sprint(time.Now().UnixNano())
	a.Account += suffix
	b.Account += suffix
	a.ID += time.Now().UnixNano() % 1000000000
	b.ID = a.ID + 1
	w := LoveForeverWorldInitial("love-world-" + suffix)
	dir := t.TempDir()
	one, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	two := one
	config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if config != "" {
		one, err = storage.OpenConfig(config)
		if err != nil {
			t.Fatal(err)
		}
		two, err = storage.OpenConfig(config)
		if err != nil {
			t.Fatal(err)
		}
	}
	makers := map[string]func() *storage.Role{a.Account: func() *storage.Role { return a }, b.Account: func() *storage.Role { return b }, w.Account: func() *storage.Role { return w }}
	_, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, acc := range []string{a.Account, b.Account} {
			if _, er := e.LoveForever(rs[w.Account], rs[acc], nil, "enter", nil); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	args := gameconfig.Row{"targetPlayerId": b.ID, "giftId": int64(157003), "giftNum": int64(1), "blessing": "真实赠礼", "doubleCheck": false}
	apply := func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[a.Account], nonce, 7, "loveForever.sendGift", args, func(c *storage.Role) (any, error) {
			return e.LoveForever(rs[w.Account], c, rs[b.Account], "sendGift", args)
		})
		return er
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
	parallel(apply)
	current, err := one.TransactionMany(makers, func(rs map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if Get(current[a.Account], Key(13005, 157003)) != 9 || Get(current[a.Account], Key(13005, 157006)) != 1 || Get(current[b.Account], Key(13005, 157000)) != 100 {
		t.Fatal("partial-inventory replay double-spent or double-awarded")
	}
	state, err := e.loveWorld(current[w.Account])
	if err != nil || len(state.Shows) != 1 || len(state.Members[b.ID].Bag) != 1 {
		t.Fatal("duplicate meeting or gift bag", err)
	}
	_, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[a.Account], nonce, 7, "loveForever.sendGift", gameconfig.Row{"changed": true}, func(c *storage.Role) (any, error) { return nil, nil })
		return er
	})
	if !IsRefusal(err) {
		t.Fatal("changed fingerprint accepted", err)
	}
	before, _ := json.Marshal(current)
	_, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.LoveForever(rs[w.Account], rs[a.Account], rs[b.Account], "sendGift", args); er != nil {
			return er
		}
		return errors.New("abort transfer")
	})
	if err == nil {
		t.Fatal("rollback missing")
	}
	third, err := storage.New(dir)
	if config != "" {
		third, err = storage.OpenConfig(config)
	}
	if err != nil {
		t.Fatal(err)
	}
	after, err := third.TransactionMany(makers, apply)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(after)
	if string(before) != string(raw) {
		t.Fatal("rollback/reopen/replay mismatch")
	}
	claim := func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[b.Account], nonce, 8, "loveForever.getGiftBag", gameconfig.Row{}, func(c *storage.Role) (any, error) { return e.LoveForever(rs[w.Account], c, nil, "getGiftBag", nil) })
		return er
	}
	parallel(claim)
	final, err := third.TransactionMany(makers, claim)
	if err != nil {
		t.Fatal(err)
	}
	if Get(final[b.Account], Key(13005, 157006)) != 1 {
		t.Fatal("gift bag double-award")
	}
	t.Log("16 dual-store partial-inventory retries: sender debit and gift, recipient score and gift bag, world meeting, changed-fingerprint refusal, rollback and third-store reopen all exact")
}
