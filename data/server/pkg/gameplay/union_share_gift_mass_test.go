package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

// This creates the gift from server discovery/deployment/settlement, never by
// writing a winning journal fixture. Local simulation choices remain documented.
func TestUnionShareGiftMassProducerContract(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	s := open()
	defer s.Close()
	stamp := time.Now().UnixNano()
	base := stamp%1000000000000 + 1000000
	world := fmt.Sprintf("mass-gift-contract-%d-world", stamp)
	leader := fmt.Sprintf("mass-gift-contract-%d-leader", stamp)
	member := fmt.Sprintf("mass-gift-contract-%d-member", stamp)
	init := func(acc string, id int64) *storage.Role {
		return &storage.Role{Account: acc, ID: id, Attributes: map[string]any{}}
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return init(world, base) }, leader: func() *storage.Role { return init(leader, base+1) }, member: func() *storage.Role { return init(member, base+2) }}
	for i, acc := range []string{leader + "-3", leader + "-4", leader + "-5"} {
		makers[acc] = func() *storage.Role { return init(acc, base+int64(i)+3) }
	}
	unionID := base + 3
	_, err = s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{unionID: {ID: unionID, Level: 3, Leader: base + 1, Members: map[int64]UnionMember{base + 1: {ID: base + 1, Account: leader}, base + 2: {ID: base + 2, Account: member}}}}}
		for _, acc := range []string{leader + "-3", leader + "-4", leader + "-5"} {
			p := rs[acc]
			u.Guilds[unionID].Members[p.ID] = UnionMember{ID: p.ID, Account: acc}
		}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, acc := range []string{leader, member} {
			r := rs[acc]
			r.Set(Key(2004, 5006), true)
			r.Set(Key(2004, 2013), true)
			r.Set(Key(2004, 5077), true)
			r.Set(3061, now.Add(-8*24*time.Hour).Unix())
			r.Set(Key(2021, 1), 101)
			r.Set(Key(59041, 1), 7)
			r.Set(Key(90041, 1), 6)
			r.Set(Key(13005, cfg.Constants.N("WAR_GRAB_ITEM")), cfg.Constants.N("MASS_COST"))
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(acc, op string, args gameconfig.Row) any {
		t.Helper()
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.WarMassCommand(rs[world], rs[acc], rs, op, args)
			return er
		})
		if er != nil {
			t.Fatalf("%s: %v", op, er)
		}
		return out
	}
	events := call(leader, "getEventList", nil).(map[string]any)["massInfoList"].([]any)
	if len(events) != 1 {
		t.Fatalf("actual discovered rooms=%v", events)
	}
	room := events[0].(map[string]any)
	massID := room["massId"].(int64)
	city := room["eventCityTid"].(int64)
	call(leader, "begin", gameconfig.Row{"massId": massID, "timeIdx": int64(0), "soldier": int64(1), "count": int64(6), "pathList": []any{city}})
	call(member, "join", gameconfig.Row{"massId": massID, "soldier": int64(1), "count": int64(6), "pathList": []any{city}})
	now = now.Add(time.Hour)
	call(leader, "getMassInfoList", nil)
	saved, err := s.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	journal, err := readPrivate[map[int64]*WarMassSettlement](saved, "war:mass-settlements")
	if err != nil {
		t.Fatal(err)
	}
	settlement := journal[massID]
	if settlement == nil || !settlement.Win || settlement.GiftID == 0 || settlement.Report == "" {
		t.Fatalf("missing real settlement gift: %+v", settlement)
	}
	notices, err := WarMassDeliveries(saved, map[int64]bool{}, unionID)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range notices {
		if p.OpCode == 20130104 {
			v := p.Data.(map[string]any)["record"].(map[string]any)
			if v["shareGiftId"] != settlement.GiftID {
				t.Fatal("unbound producer gift")
			}
			seen[p.Account] = true
		}
	}
	if !seen[leader] || !seen[member] {
		t.Fatal("missing participant production notice", seen)
	}
	l, err := s.LoadOrCreate(leader, makers[leader])
	if err != nil || Get(l, Key(13005, 110299)) != 1 {
		t.Fatal("actual configured gift item missing", err)
	}
	giftID := settlement.GiftID
	var login, before, claim, after any
	_, err = s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var er error
		login, er = e.UnionShareGift(rs[world], rs[member], "login", unionID, 0)
		if er != nil {
			return er
		}
		before, er = e.UnionShareGift(rs[world], rs[member], "get", unionID, giftID)
		if er != nil {
			return er
		}
		balance := Get(rs[member], Key(13005, 101000))
		claim, er = e.UnionShareGift(rs[world], rs[member], "receive", unionID, giftID)
		if er != nil {
			return er
		}
		if Get(rs[member], Key(13005, 101000)) != balance+10 {
			return fmt.Errorf("gift award absent")
		}
		after, er = e.UnionShareGift(rs[world], rs[member], "get", unionID, giftID)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	reopened := open()
	defer reopened.Close()
	_, err = reopened.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.UnionShareGift(rs[world], rs[member], "receive", unionID, giftID)
		return er
	})
	if !IsRefusal(err) {
		t.Fatal("reopened duplicate received", err)
	}
	if path := os.Getenv("SHIGUANG_UNION_SHARE_MASS_FIXTURE"); path != "" {
		raw, er := json.MarshalIndent(map[string]any{"login": login, "before": before, "receive": claim, "after": after, "notices": notices}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
