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

func TestVoyageBuildConcurrentRollback(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
	account := fmt.Sprintf("voyage-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91500, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5033), true)
		r.Set(1061, 1)
		return r
	}
	mutate := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
	}
	if err := mutate(a, func(r *storage.Role) error {
		if err := e.VoyageBuildProject(r); err != nil {
			return err
		}
		_, err := e.GenericActivityClaim(r, 850, []int64{1}, false)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	prepared, err := a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	preparedHammers := Get(prepared, Key(13005, 110195))
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	operation := func(seq int64) func(*storage.Role) error {
		return func(r *storage.Role) error {
			_, err := e.LimitedReceipt(r, nonce, seq, "voyage.usrHammer", map[string]any{"activityId": int64(850)}, func(c *storage.Role) (any, error) { return e.VoyageBuild(c, "usrHammer", nil) })
			return err
		}
	}
	abort := errors.New("injected rollback")
	if err := mutate(a, func(r *storage.Role) error {
		if err := operation(1)(r); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := mutate(s, operation(1)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	state, err := voyageState(r)
	if err != nil || state.Built != 1 || Get(r, Key(13005, 110195)) != preparedHammers || Get(r, Key(13005, 101000)) != 1 {
		t.Fatalf("double debit/reward or rollback: %+v %v", state, err)
	}
	for seq := int64(2); seq <= 4; seq++ {
		if err := mutate(a, operation(seq)); err != nil {
			t.Fatal(err)
		}
	}
	if err := mutate(a, operation(5)); !IsRefusal(err) {
		t.Fatal("completed build accepted", err)
	}
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110195)) != preparedHammers-1 || Get(r, Key(13005, 101000)) != 10 {
		t.Fatal("four stage accounting")
	}
	project, err := e.activityProgress(r, VoyageBuildActivityID)
	if err != nil {
		t.Fatal(err)
	}
	project.Tiers[1] = true
	e.projectGenericActivity(r, voyageBuildDefinition(), project)
	if Get(r, Key(21063, (VoyageBuildActivityID*10000+131*10)*10)) != 1 {
		t.Fatal("original voyage fund condition 131 not projected")
	}
	other := maker()
	other.ID++
	if err := writePrivate(other, "voyage-build:v1", voyageBuildState{Built: 2}); err != nil {
		t.Fatal(err)
	}
	out, err := e.VoyageBuild(r, "enter", []*storage.Role{r, other, other})
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["totalScore"] != int64(6) {
		t.Fatal("actual server total", out)
	}
	r.Set(Key(2004, 5033), false)
	if _, err = e.VoyageBuild(r, "enter", nil); !IsRefusal(err) {
		t.Fatal("locked accepted")
	}
}
