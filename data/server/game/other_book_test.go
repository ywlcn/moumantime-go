package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestOtherBookUsesOwnerCountersAndReleaseGates(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := "public-book-owner"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(p *storage.Role) error {
		p.Set(3061, now.Unix())
		p.Set(gameplay.Key(5163, 148020), 3)
		p.Set(gameplay.Key(6163, 148020), 2)
		p.Set(gameplay.Key(3163, 148020), 7)
		p.Set(gameplay.Key(4163, 148020), 12)
		p.Set(gameplay.Key(15163, 148020), 99)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	query := func(want bool) map[string]any {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: "book-viewer", RoleID: 88, Authenticated: true}, proto.Request{Sequence: 1, Module: "other", Operation: "getOtherBookInfo", Data: map[string]any{"roleId": r.ID, "serverId": r.ID / 1000000}})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("query %v %v", out.Response.Code, err)
		}
		if !want {
			return nil
		}
		return out.Response.Data.(map[string]any)
	}
	d := query(true)
	list := d["bookInfoList"].([]any)
	if len(list) != 1 {
		t.Fatalf("list %v", list)
	}
	b := list[0].(map[string]any)
	if b["bookTid"] != int64(148020) || b["lv"] != int64(3) || b["star"] != int64(2) || b["conValue"] != int64(5) {
		t.Fatalf("book %v", b)
	}
	dayOne := d["totalCount"].(int64)
	_, err = s.Transaction(account, initial, func(p *storage.Role) error {
		p.Set(gameplay.Key(13005, 149000), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	withPiece := query(true)
	if withPiece["totalCount"].(int64) != dayOne+1 || len(withPiece["bookInfoList"].([]any)) != 1 {
		t.Fatal("piece should reveal a locked-day book without granting ownership")
	}
	now = now.Add(100 * 24 * time.Hour)
	if query(true)["totalCount"].(int64) <= dayOne {
		t.Fatal("release day did not expand catalogue")
	}
	_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(4163, 148020), 6); return nil })
	if err != nil {
		t.Fatal(err)
	}
	query(false)
}
