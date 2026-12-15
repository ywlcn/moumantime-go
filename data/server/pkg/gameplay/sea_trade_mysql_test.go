package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSeaPersonalMySQLConcurrentClaim(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	a, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("sea-claim-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		return &storage.Role{ID: time.Now().UnixNano() % 1000000000000, Account: account, Attributes: map[string]any{}}
	}
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(1061, r.ID)
		r.Set(5001, 29)
		r.Set(3061, now.Unix()-86400*30)
		r.Set(Key(2004, 6141), 1)
		g := cfg.Tables["Giant"][0].N("tid")
		r.Set(Key(1022, g), 1)
		if _, er := e.SeaPersonal(r, "getShipInfo", nil); er != nil {
			return er
		}
		// Pin the three previously unsupported real cargo kinds so SQL
		// concurrency coverage cannot miss them through weighted randomness.
		ships, er := seaState(r)
		if er != nil {
			return er
		}
		ships.Ships[1].AwardData = &Award{IDs: []int64{Key(13005, 173901), Key(13005, 122215), Key(13005, 149003)}, Counts: []int64{6, 6, 2}}
		ships.Ships[1].Cargo = []SeaCargo{{RewardID: 129, Remaining: 6}, {RewardID: 150, Remaining: 6}, {RewardID: 200, Remaining: 2}}
		if er = writePrivate(r, "seaTrade", ships); er != nil {
			return er
		}
		if er := e.SetSeaTeam(r, 5, []int64{501}, []int64{g}); er != nil {
			return er
		}
		_, er = e.SeaPersonal(r, "trade", gameconfig.Row{"slotId": 1, "teamType": 5})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := seaState(r)
	if err != nil {
		t.Fatal(err)
	}
	ship := s.Ships[1]
	// Sharing and its cooldown commit together even across independent caches.
	chatScope, err := e.ChatScope(r, "1-")
	if err != nil {
		t.Fatal(err)
	}
	shareContent := fmt.Sprintf("%d|%d|null|%s|undefined", ship.ShipID, r.ID, ship.UUID)
	shareResults := make(chan error, 2)
	var shareWG sync.WaitGroup
	for _, store := range []*storage.Store{a, b} {
		shareWG.Add(1)
		go func() {
			defer shareWG.Done()
			_, er := store.TransactionMany(map[string]func() *storage.Role{account: initial, chatScope: func() *storage.Role { return ChatInitial(chatScope) }}, func(rs map[string]*storage.Role) error {
				_, er := e.SeaChatShare(rs[chatScope], rs[account], rs[account], "1-", shareContent)
				return er
			})
			shareResults <- er
		}()
	}
	shareWG.Wait()
	close(shareResults)
	shareOK, shareDenied := 0, 0
	for er := range shareResults {
		if er == nil {
			shareOK++
		} else if IsRefusal(er) {
			shareDenied++
		} else {
			t.Fatal(er)
		}
	}
	if shareOK != 1 || shareDenied != 1 {
		t.Fatalf("share race %d/%d", shareOK, shareDenied)
	}
	chatRoom, err := b.LoadOrCreate(chatScope, func() *storage.Role { return ChatInitial(chatScope) })
	if err != nil {
		t.Fatal(err)
	}
	chatHistory, _, err := ChatRead(chatRoom, 0)
	if err != nil || len(chatHistory) != 1 || chatHistory[0].ContentType != 15 {
		t.Fatal("share history not durable", err)
	}
	now = time.UnixMilli(ship.EndTime)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := store.Transaction(account, initial, func(r *storage.Role) error {
				_, er := e.SeaPersonal(r, "getReward", gameconfig.Row{"slotId": 1})
				return er
			})
			results <- er
		}()
	}
	wg.Wait()
	close(results)
	success, denied := 0, 0
	for er := range results {
		if er == nil {
			success++
		} else if IsRefusal(er) {
			denied++
		} else {
			t.Fatal(er)
		}
	}
	if success != 1 || denied != 1 {
		t.Fatalf("claim race %d/%d", success, denied)
	}
	c, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r, err = c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range ship.AwardData.IDs {
		if Get(r, id) != ship.AwardData.Counts[i] {
			t.Fatalf("duplicate/lost reward %d", id)
		}
	}
	s, err = seaState(r)
	if err != nil || len(s.Records) != 1 || s.Ships[1].StartTime != 0 {
		t.Fatal("durable voyage record", err)
	}
	if len(s.Records[0].Team.Giants) != 1 {
		t.Fatal("battle snapshot lost")
	}
	before := Get(r, Key(13005, 101000))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(1022, 102001), 1)
		r.Set(Key(10022, 102001), 1000000000)
		r.Set(Key(11022, 102001), 1000000000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	results = make(chan error, 2)
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := store.Transaction(account, initial, func(r *storage.Role) error {
				_, er := e.SeaGuideFight(r)
				return er
			})
			results <- er
		}()
	}
	wg.Wait()
	close(results)
	success, denied = 0, 0
	for er := range results {
		if er == nil {
			success++
		} else if IsRefusal(er) {
			denied++
		} else {
			t.Fatal(er)
		}
	}
	if success != 1 || denied != 1 {
		t.Fatalf("guide race %d/%d", success, denied)
	}
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || Get(r, 6309) != 1 || Get(r, Key(13005, 101000)) != before+10 {
		t.Fatal("guide durable reward", err)
	}
}
