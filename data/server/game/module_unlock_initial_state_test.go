package game_test

import (
	"fmt"
	"os"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestNewlyUnlockedModulesHaveValidInitialLoginState(t *testing.T) {
	var store *storage.Store
	var err error
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		store, err = storage.OpenConfig(config)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("first-unlock-%d", now.UnixNano())
	role, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(5001, 1751)
		r.Set(1007, 13)
		r.Set(3061, now.Unix()-365*86400)
		if gameplay.Get(r, 15122) != 0 {
			return fmt.Errorf("fixture already has resonance")
		}
		return engine.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, mod := range []int64{5005, 5103, 3101, 2040, 2047, 6015, 6400} {
		if gameplay.Get(role, gameplay.Key(2004, mod)) != 1 {
			t.Fatalf("age/day did not naturally unlock %d", mod)
		}
	}
	resonance := gameplay.Get(role, 15122)
	if resonance != 1 || cfg.Get("PloyResonance", resonance) == nil {
		t.Fatalf("first-login resonance has no original config row: %d", resonance)
	}
	if len(role.Data[gameplay.TreasureKey]) == 0 || len(role.Data[gameplay.SchoolProductionKey]) == 0 {
		t.Fatal("new module initial state was deferred until a second request")
	}
	opened := gameplay.Get(role, gameplay.Key(4004, 5005))
	role, err = store.Transaction(account, func() *storage.Role { return user.Initial(account) }, engine.Sync)
	if err != nil || gameplay.Get(role, 15122) != 1 || gameplay.Get(role, gameplay.Key(4004, 5005)) != opened {
		t.Fatalf("replay changed first unlock state: %v", err)
	}
}
