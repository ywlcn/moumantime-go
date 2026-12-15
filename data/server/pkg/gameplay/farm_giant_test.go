package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFarmGiantGrantFormationReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			return storage.OpenConfig(p)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("farm-giant-test-%d", time.Now().UnixNano())
	id := time.Now().UnixNano()%1000000000000 + 1000000
	init := func() *storage.Role { return &storage.Role{ID: id, Account: account, Attributes: map[string]any{}} }
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		for _, key := range []int64{40103020, 20501012, 201611010} {
			if err := e.reconcileFarmGiant(r); err != nil {
				return err
			}
			if Get(r, 10200201022) != 0 {
				t.Fatal("grant before farm story complete")
			}
			r.Set(key, 1)
		}
		r.Set(5001, 10)
		r.Set(1007, 2)
		r.Set(10200101022, 1)
		r.Set(10200102022, 20)
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, 10200201022) != 1 || Get(r, 10200202022) != 1 {
			t.Fatal("Shennong not granted")
		}
		return e.SetCombatTeam(r, []int64{1, 2}, []int64{102001, 102002})
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, 101024) != 102001 || Get(r, 201024) != 102002 || Get(r, 11200213005) != 0 {
			t.Fatal("formation lost or duplicate grant")
		}
		delete(r.State, "farm-giant:v1")
		r.Set(10200202022, 8)
		if err := e.reconcileFarmGiant(r); err != nil {
			return err
		}
		if Get(r, 10200202022) != 8 || Get(r, 11200213005) != 0 {
			t.Fatal("existing giant overwritten")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
