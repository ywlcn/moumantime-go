package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSeaUnionBattleMySQLConcurrentCargo(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	nonce := time.Now().UnixNano() % 1000000000000
	old := c.ID
	c.ID += nonce
	c.Account += fmt.Sprint(nonce)
	w.Account += fmt.Sprint(nonce)
	u.Account += fmt.Sprint(nonce)
	w.ID += nonce
	u.ID += nonce
	registry, _ := ReadUnions(u)
	g := registry.Guilds[55]
	member := g.Members[old]
	delete(g.Members, old)
	member.ID = c.ID
	member.Account = c.Account
	g.Members[c.ID] = member
	g.Leader = c.ID
	if err := writePrivate(u, "unions", registry); err != nil {
		t.Fatal(err)
	}
	attacker := egyptAutoClone(d)
	attacker.ID = nonce + 500
	attacker.Account = fmt.Sprintf("union-battle-attacker-%d", nonce)
	attacker.Set(Key(10022, 102001), 1000000000)
	attacker.Set(Key(11022, 102001), 1000000000)
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	original, before := map[int64]int64{}, map[int64]int64{}
	for _, slot := range fleets[55].List {
		for i, id := range slot.AwardData.IDs {
			original[id] += slot.AwardData.Counts[i]
			before[id] = Get(attacker, id)
		}
	}
	now = now.Add(4 * time.Hour)
	args := gameconfig.Row{"uuid": uuid, "unionId": 55, "targetPlayerId": c.ID, "teamType": 9}
	cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg != "" {
			s, err = storage.OpenConfig(cfg)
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
	if cfg != "" {
		b = open()
		defer b.Close()
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range []*storage.Role{w, u, c, attacker} {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	call := func(s *storage.Store, abort bool) error {
		_, err := s.TransactionMany(inits, func(roles map[string]*storage.Role) error {
			_, err := e.SeaUnionFight(roles[w.Account], roles[u.Account], roles[attacker.Account], roles[c.Account], args)
			if err != nil {
				return err
			}
			if abort {
				return errors.New("battle commit failure")
			}
			return nil
		})
		return err
	}
	if err = call(a, true); err == nil || IsRefusal(err) {
		t.Fatal("battle did not reach injected rollback", err)
	}
	ch := make(chan error, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- call(s, false) }()
	}
	wg.Wait()
	close(ch)
	success := int64(0)
	for err := range ch {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		} else {
			t.Log(err)
		}
	}
	if success == 0 {
		t.Fatal("no real combat committed")
	}
	reopened := open()
	defer reopened.Close()
	actual, err := reopened.LoadOrCreate(attacker.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	world, err := reopened.LoadOrCreate(w.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](world, seaUnionKey)
	f := fleets[55]
	if Get(actual, 2309) != success || int64(len(f.Battles)) != success || f.BattleNum != success {
		t.Fatal("commit count mismatch", success, len(f.Battles), f.BattleNum)
	}
	remain := map[int64]int64{}
	for _, slot := range f.List {
		for i, id := range slot.AwardData.IDs {
			remain[id] += slot.AwardData.Counts[i]
		}
	}
	for id, n := range original {
		if remain[id]+Get(actual, id)-before[id] != n {
			t.Fatal("concurrent cargo inflation", id)
		}
	}
	captainBefore, err := reopened.LoadOrCreate(c.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	initialBalance := map[int64]int64{}
	for _, id := range f.Shares[c.ID].IDs {
		initialBalance[id] = Get(captainBefore, id)
	}
	now = now.Add(6 * time.Hour)
	for i := 0; i < 2; i++ {
		_, err = reopened.TransactionMany(inits, func(roles map[string]*storage.Role) error {
			out, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[c.Account], nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 1})
			if err == nil && len(out.(map[string]any)["battleList"].([]SeaBattle)) == 0 {
				return errors.New("claim lost battle history")
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	captainAfter, err := reopened.LoadOrCreate(c.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range f.Shares[c.ID].IDs {
		if Get(captainAfter, id)-initialBalance[id] != f.Shares[c.ID].Counts[i] {
			t.Fatal("claim after raid mismatch", id)
		}
	}
}

func TestSeaUnionBattleConservesCargoAndSnapshot(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2}); err != nil {
		t.Fatal(err)
	}
	attacker := egyptAutoClone(d)
	attacker.ID = 1000
	attacker.Account = "real-opponent-fixture"
	attacker.Set(Key(10022, 102001), 1000000000)
	attacker.Set(Key(11022, 102001), 1000000000)
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	original := map[int64]int64{}
	for _, slot := range fleets[55].List {
		for i, id := range slot.AwardData.IDs {
			original[id] += slot.AwardData.Counts[i]
		}
	}
	// Changing the captain after appointment cannot rewrite the frozen defense.
	c.Set(Key(10022, 102001), 1000000000000)
	c.Set(Key(11022, 102001), 1000000000000)
	now = now.Add(4 * time.Hour)
	args := gameconfig.Row{"uuid": uuid, "unionId": 55, "targetPlayerId": c.ID, "teamType": 9}
	out, err = e.SeaUnionFight(w, u, attacker, c, args)
	if err != nil {
		t.Fatal(err)
	}
	if !out.(map[string]any)["fightResult"].(battle.Result).Win {
		t.Fatal("snapshot was replaced")
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f := fleets[55]
	remaining := map[int64]int64{}
	for _, slot := range f.List {
		for i, id := range slot.AwardData.IDs {
			remaining[id] += slot.AwardData.Counts[i]
		}
	}
	for id, n := range original {
		if remaining[id]+Get(attacker, id) != n {
			t.Fatal("cargo inflation", id, n, remaining[id], Get(attacker, id))
		}
	}
	if len(f.Battles) != 1 || f.BattleNum != 1 || Get(attacker, 2309) != 1 {
		t.Fatal("missing actual battle state")
	}
	if _, err = e.SeaUnionFight(w, u, d, c, args); !IsRefusal(err) {
		t.Fatal("own guild raid allowed", err)
	}
	now = now.Add(6 * time.Hour)
	if _, err = e.SeaUnionFight(w, u, attacker, c, args); !IsRefusal(err) {
		t.Fatal("expired fleet fight", err)
	}
}
