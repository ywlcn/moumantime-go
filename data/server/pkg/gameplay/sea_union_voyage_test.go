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

func TestSeaUnionVoyageSplitNoEarlyClaimAndPersist(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 0}); err != nil {
		t.Fatal(err)
	}
	other := egyptAutoClone(d)
	other.ID = 3
	other.Account = "fixture-member-3"
	if _, err = e.SeaUnion(w, u, other, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 0}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaUnion(w, u, d, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2}); !IsRefusal(err) {
		t.Fatal("early claim", err)
	}
	now = now.Add(4 * time.Hour)
	if _, err = e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil); err != nil {
		t.Fatal(err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f := fleets[55]
	for i, key := range f.List[1].AwardData.IDs {
		sum := int64(0)
		for _, id := range []int64{d.ID, other.ID} {
			for j, k := range f.Shares[id].IDs {
				if k == key {
					sum += f.Shares[id].Counts[j]
				}
			}
		}
		if sum != f.List[1].AwardData.Counts[i] {
			t.Fatal("cargo split created or lost resources")
		}
	}
	if f.StartTime == 0 || f.EndTime != now.Add(6*time.Hour).UnixMilli() {
		t.Fatal("wrong departure duration")
	}
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 3, "donateCount": 0}); !IsRefusal(err) {
		t.Fatal("boarding after departure")
	}
	now = now.Add(6 * time.Hour)
	out, err = e.SeaUnion(w, u, d, nil, "getUnionShipInfo", nil)
	if err != nil || out.(map[string]any)["claimableSlotId"] != int64(2) {
		t.Fatal("claimable projection", out, err)
	}
	out, err = e.SeaUnion(w, u, d, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
	if err != nil {
		t.Fatal(err)
	}
	award := out.(map[string]any)["awardData"].(*Award)
	if len(award.IDs) == 0 {
		t.Fatal("no cargo delivered")
	}
	again, err := e.SeaUnion(w, u, d, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
	if err != nil || len(again.(map[string]any)["awardData"].(*Award).IDs) != 0 {
		t.Fatal("replay cargo")
	}
	if _, err = e.SeaUnion(w, u, c, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2}); !IsRefusal(err) {
		t.Fatal("captain stole another slot")
	}
	record, err := e.SeaUnion(w, u, d, nil, "getUnionTradeRecord", nil)
	if err != nil || len(record.(map[string]any)["unionList"].([]map[string]any)) != 1 {
		t.Fatal("real record missing", err)
	}
}

func TestSeaUnionVoyageMySQLConcurrentClaim(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	suffix := fmt.Sprintf("-voyage-%d", time.Now().UnixNano())
	for _, r := range []*storage.Role{w, u, c, d} {
		r.Account += suffix
	}
	registry, _ := ReadUnions(u)
	g := registry.Guilds[55]
	for _, r := range []*storage.Role{c, d} {
		v := g.Members[r.ID]
		delete(g.Members, r.ID)
		r.ID += time.Now().UnixNano() % 1000000000000
		v.ID = r.ID
		v.Account = r.Account
		g.Members[r.ID] = v
	}
	g.Leader = c.ID
	w.ID += time.Now().UnixNano() % 1000000000000
	u.ID += time.Now().UnixNano() % 1000000000000
	if err := writePrivate(u, "unions", registry); err != nil {
		t.Fatal(err)
	}
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 0}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Hour)
	if _, err = e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil); err != nil {
		t.Fatal(err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	share := fleets[55].Shares[d.ID]
	before := map[int64]int64{}
	for _, key := range share.IDs {
		before[key] = Get(d, key)
	}
	config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if config != "" {
			s, err = storage.OpenConfig(config)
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
	if config != "" {
		b = open()
		defer b.Close()
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range []*storage.Role{w, u, d} {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	var wg sync.WaitGroup
	_, abortErr := a.TransactionMany(inits, func(roles map[string]*storage.Role) error {
		_, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[d.Account], nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
		if err != nil {
			return err
		}
		return errors.New("injected cargo commit failure")
	})
	if abortErr == nil || IsRefusal(abortErr) {
		t.Fatal("cargo did not reach rollback", abortErr)
	}
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.TransactionMany(inits, func(roles map[string]*storage.Role) error {
				_, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[d.Account], nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2})
				return err
			})
			ch <- err
		}()
	}
	wg.Wait()
	close(ch)
	for err := range ch {
		if err != nil {
			t.Fatal(err)
		}
	}
	reopened := open()
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(d.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, key := range share.IDs {
		if Get(r, key)-before[key] != share.Counts[i] {
			t.Fatal("concurrent overclaim", key)
		}
	}
}
