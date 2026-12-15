package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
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

func TestPetResetConcurrentRefundAndReopen(t *testing.T) {
	file, dir := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"), t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file != "" {
			s, err = storage.OpenConfig(file)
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
	if file != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("pet-reset-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 970), 1)
		r.Set(gameplay.Key(13005, 101000), 1000)
		r.Set(gameplay.Key(13005, 110237), 10000)
		if err := e.Grant(r, gameplay.NewAward(), 115001, 3); err != nil {
			return err
		}
		if err := e.PetDevelop(r, "levelUp", 115001, 2); err != nil {
			return err
		}
		return e.PetDevelop(r, "starUp", 115001, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	petID := int64(115001)
	call := func(s *storage.Store) (message.Result, error) {
		reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "pet", Operation: "resetLv", Data: map[string]any{"tid": petID}})
	}
	// Grant overflow happens after the fee and reset; the transaction must roll back all of them.
	_, err = a.Transaction(account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110237), int64(9007199254740991)); return nil })
	if err != nil {
		t.Fatal(err)
	}
	out, err := call(a)
	if err != nil || out.Response.Code == nil {
		t.Fatal("overflow accepted", err)
	}
	x, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(x, gameplay.Key(2071, 115001)) != 3 || gameplay.Get(x, gameplay.Key(3071, 115001)) != 1 || gameplay.Get(x, gameplay.Key(13005, 101000)) != 1000 {
		t.Fatal("failed reset committed partial changes")
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110237), 9925); return nil })
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, s := range []*storage.Store{a, b} {
		wg.Add(1)
		go func(s *storage.Store) {
			defer wg.Done()
			out, err := call(s)
			if err == nil && out.Response.Code != nil {
				err = fmt.Errorf("refused %v", out.Response.Code)
			}
			errs <- err
		}(s)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	c := open()
	defer c.Close()
	x, err = c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[int64]int64{gameplay.Key(2071, 115001): 1, gameplay.Key(3071, 115001): 1, gameplay.Key(1071, 115001): 1, gameplay.Key(13005, 110237): 10000, gameplay.Key(13005, 115001): 1, gameplay.Key(13005, 101000): 800} {
		if got := gameplay.Get(x, key); got != want {
			t.Fatalf("attribute %d got %d want %d", key, got, want)
		}
	}
	petID = 115011
	_, err = a.Transaction(account, initial, func(r *storage.Role) error { return e.Grant(r, gameplay.NewAward(), petID, 1) })
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []int64{gameplay.Key(33071, petID), gameplay.Key(32071, petID*10+1)} {
		_, err = a.Transaction(account, initial, func(r *storage.Role) error { r.Set(key, 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		out, err = call(a)
		if err != nil || out.Response.Code == nil {
			t.Fatal("unsupported advanced reset accepted", err)
		}
		_, err = a.Transaction(account, initial, func(r *storage.Role) error { r.Set(key, 0); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
}
