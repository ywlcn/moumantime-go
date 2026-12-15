package gameplay

import (
	"encoding/json"
	"errors"
	"reflect"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSeaGoldLocalTransactionConcurrencyRollbackReopen(t *testing.T) {
	e, w, u, c, _ := seaUnionFixture(t)
	c.Set(Key(2004, 6143), 1)
	c.Set(Key(13005, 171002), 1)
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range []*storage.Role{w, u, c} {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	mutate := func(abort bool) error {
		_, er := s.TransactionMany(inits, func(roles map[string]*storage.Role) error {
			_, er := e.SeaGold(roles[w.Account], roles[u.Account], roles[c.Account], "goGoldFleet")
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback fixture")
			}
			return nil
		})
		return er
	}
	if err = mutate(true); err == nil || IsRefusal(err) {
		t.Fatal("abort not reached", err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); ch <- mutate(false) }()
	}
	wg.Wait()
	close(ch)
	success := 0
	for er := range ch {
		if er == nil {
			success++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if success != 1 {
		t.Fatalf("one token produced %d fleets", success)
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	saved, err := s.LoadOrCreate(c.Account, nil)
	if err != nil || Get(saved, Key(13005, 171002)) != 0 {
		t.Fatal("durable token", err)
	}
	world, err := s.LoadOrCreate(w.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](world, seaUnionKey)
	if err != nil || len(fleets) != 1 || state(world)["sea:gold:sequence"] != 1 {
		t.Fatal("rollback/reopen fleet mismatch", err)
	}
}

func TestSeaGoldRealTokenMultipleFleetVoyageClaim(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	c.Set(Key(2004, 6143), 1)
	d.Set(Key(2004, 6143), 1)
	c.Set(Key(13005, 171002), 3)
	if _, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID}); err != nil {
		t.Fatal(err)
	}
	normal, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	normalUUID := normal[55].UUID
	list := func() []map[string]any {
		t.Helper()
		out, err := e.SeaGold(w, u, c, "getGoldenShipInfo")
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]any)["goldenShipList"].([]map[string]any)
	}
	if len(list()) != 0 {
		t.Fatal("invented golden fleet")
	}
	if _, err := e.SeaGold(w, u, d, "goGoldFleet"); !IsRefusal(err) {
		t.Fatal("missing token", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := e.SeaGold(w, u, c, "goGoldFleet"); err != nil {
			t.Fatal(err)
		}
	}
	if Get(c, Key(13005, 171002)) != 1 || len(list()) != 2 {
		t.Fatal("summon cost/list")
	}
	if _, err := e.SeaGold(w, u, c, "goGoldFleet"); !IsRefusal(err) {
		t.Fatal("union day limit", err)
	}
	gold := list()[0]
	uuid := gold["uuid"].(string)
	if gold["goldFleet"] != true || gold["captain"] != c.ID {
		t.Fatal("wrong owner/type")
	}
	for _, slot := range gold["list"].([]*SeaUnionSlot) {
		if slot.ShipID != 6 || len(slot.Cargo) == 0 {
			t.Fatal("not configured golden cargo")
		}
	}
	if _, err := e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SeaUnion(w, u, c, nil, "refreshUnionShip", gameconfig.Row{"uuid": uuid}); err != nil {
		t.Fatal(err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	if fleets[55].UUID != normalUUID || fleets[55].RefreshCount != 0 || len(fleets[55].List[1].Members) != 0 {
		t.Fatal("gold operation corrupted ordinary fleet")
	}
	f := seaFleetByUUID(fleets, 55, uuid)
	if f.List[0].ShipID != 6 || f.RefreshCount != 1 || f.List[1].Members[0] != d.ID {
		t.Fatal("gold refresh/passengers lost")
	}
	out, err := e.SeaUnion(w, u, c, nil, "getDonation", gameconfig.Row{"uuid": uuid})
	if err != nil || len(out.(map[string]any)["awardData"].(*Award).IDs) == 0 {
		t.Fatal("gold donation", err)
	}
	// Serialize/reopen state, then let the existing lifecycle freeze actual shares.
	b, _ := json.Marshal(w)
	w = &storage.Role{}
	if err = json.Unmarshal(b, w); err != nil {
		t.Fatal(err)
	}
	now := e.Now()
	e.Now = func() time.Time { return now.Add(11 * time.Hour) }
	list()
	out, err = e.SeaUnion(w, u, d, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
	if err != nil {
		t.Fatal(err)
	}
	award := out.(map[string]any)["awardData"].(*Award)
	if len(award.IDs) == 0 {
		t.Fatal("missing owned voyage award")
	}
	before, _ := json.Marshal(d.Attributes)
	out, err = e.SeaUnion(w, u, d, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
	if err != nil || len(out.(map[string]any)["awardData"].(*Award).IDs) != 0 {
		t.Fatal("duplicate claim", err)
	}
	after, _ := json.Marshal(d.Attributes)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("repeat claim changed inventory")
	}
	e.Now = func() time.Time { return now.Add(24 * time.Hour) }
	if _, err = e.SeaGold(w, u, c, "goGoldFleet"); err != nil {
		t.Fatal("daily reset", err)
	}
}

func TestSeaGoldBattleConservesCargoAndSnapshot(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	c.Set(Key(2004, 6143), 1)
	c.Set(Key(13005, 171002), 1)
	if _, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID}); err != nil {
		t.Fatal(err)
	}
	out, err := e.SeaGold(w, u, c, "goGoldFleet")
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["goldenShipList"].([]map[string]any)[0]["uuid"].(string)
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
	for _, slot := range seaFleetByUUID(fleets, 55, uuid).List {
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
	f := seaFleetByUUID(fleets, 55, uuid)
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
