package progression

import (
	"context"
	"encoding/json"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

// Fixed production account names are exercised only in this isolated JSON store.
func TestSeaUnionTimerDepartureCancellation(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	a := &storage.Role{ID: 1, Account: "timer-sea-captain", Attributes: map[string]any{}}
	a.Set(1061, 1)
	a.Set(5001, 1751)
	a.Set(gameplay.Key(1022, 102001), 1)
	a.Set(gameplay.Key(1024, 1), 102001)
	a.Set(3061, now.Unix()-366*86400)
	a.Set(gameplay.Key(2004, 6141), 1)
	g := &gameplay.UnionData{ID: 55, Level: 6, Leader: a.ID, Members: map[int64]gameplay.UnionMember{}}
	for id := int64(1); id <= 20; id++ {
		g.Members[id] = gameplay.UnionMember{ID: id, Account: a.Account, Joined: now.Unix() - 172800}
	}
	raw, _ := json.Marshal(&gameplay.UnionRegistry{NextID: 56, Guilds: map[int64]*gameplay.UnionData{55: g}})
	_, err = s.TransactionMany(map[string]func() *storage.Role{seaUnionAccount: seaUnionInitial, unionAccount: unionInitial, a.Account: func() *storage.Role { return a }}, func(rs map[string]*storage.Role) error {
		rs[unionAccount].Data = map[string]json.RawMessage{"unions": raw}
		_, err := e.SeaUnion(rs[seaUnionAccount], rs[unionAccount], rs[a.Account], rs[a.Account], "appointCaptain", gameconfig.Row{"targetPlayerId": a.ID})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &message.Context{Store: s, Engine: e, Initialize: func(string) *storage.Role { return a }}
	now = now.Add(time.Duration(cfg.Constants.N("SEA_TRADE_SIGN_TIME"))*time.Second + time.Second)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err = advanceSeaUnionTimer(cancelled, c); err != context.Canceled {
		t.Fatal("cancel ignored", err)
	}
	w, _ := s.LoadOrCreate(seaUnionAccount, nil)
	fs, _ := gameplay.SeaUnionSnapshot(w)
	if fs[55].StartTime != 0 {
		t.Fatal("cancelled timer changed fleet")
	}
	if err = advanceSeaUnionTimer(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	w, _ = s.LoadOrCreate(seaUnionAccount, nil)
	fs, _ = gameplay.SeaUnionSnapshot(w)
	if fs[55].StartTime == 0 || !fs[55].DepartureNotified {
		t.Fatal("idle timer did not depart")
	}
	if err = advanceSeaUnionTimer(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: a.Account, RoleID: a.ID, Authenticated: true}
	count := 0
	for _, p := range c.Drain(session) {
		if p.OpCode == 200703 {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("departure notifications %d", count)
	}
}
