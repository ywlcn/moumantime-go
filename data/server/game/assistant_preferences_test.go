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
)

func TestAssistantShopReplaceClearAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := "assistant-shop-settings"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(1018, 10004), 299); return nil })
	if err != nil {
		t.Fatal(err)
	}
	coins := gameplay.Get(r, gameplay.Key(13005, 101000))
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "assistant", Operation: "saveBuyGoodsInfo", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("data=%v code=%v err=%v", data, out.Response.Code, err)
		}
	}
	entry := func(id, count int64) any { return map[string]any{"goodsId": id, "buyCnt": count} }
	// Preset remains valid even though only one purchase remains today.
	call([]any{entry(10004, 2), entry(10002, 3)}, true)
	for _, data := range []any{nil, map[string]any{}, []any{entry(10004, 0)}, []any{entry(10004, -1)}, []any{entry(10004, 301)}, []any{entry(10004, 1), entry(10004, 2)}, []any{entry(10002, 1), entry(-1, 2)}, []any{map[string]any{"goodsId": 10004, "buyCnt": 1, "openFlag": true}}, []any{map[string]any{"goodsId": 10004, "buyCnt": 1.5}}} {
		call(data, false)
	}
	p, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(1161, 10004)) != 2 || gameplay.Get(p, gameplay.Key(1161, 10002)) != 3 {
		t.Fatal("invalid replacement partially mutated")
	}
	call([]any{entry(10002, 4)}, true)
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err = c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(1161, 10004)) != 0 || gameplay.Get(p, gameplay.Key(1161, 10002)) != 4 {
		t.Fatal("replacement did not persist")
	}
	if gameplay.Get(p, gameplay.Key(13005, 101000)) != coins || gameplay.Get(p, gameplay.Key(1018, 10004)) != 299 || gameplay.Get(p, 2161) != 0 || gameplay.Get(p, gameplay.Key(3161, 1)) != 0 {
		t.Fatal("saving bought items or enabled automation")
	}
	call([]any{}, true)
	p, err = s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(1161, 10002)) != 0 {
		t.Fatal("clear did not remove preset")
	}
}

func TestAssistantFigureOwnershipAndReload(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := "assistant-figure"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "assistant", Operation: "useFigure", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("data=%v code=%v err=%v", data, out.Response.Code, err)
		}
	}
	request := func(id int64) any { return map[string]any{"tid": id} }
	for _, data := range []any{nil, request(0), request(999), map[string]any{"tid": 166001, "level": 10}} {
		call(data, false)
	}
	call(request(166001), true)
	for _, row := range cfg.Tables["AssistantFigure"] {
		id := row.N("tid")
		if id == 166001 {
			continue
		}
		_, err := s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(13005, id), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		call(request(id), false)
		_, err = s.Transaction(account, initial, func(p *storage.Role) error { p.Set(gameplay.Key(8161, id), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		call(request(id), true)
		c, err := storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.LoadOrCreate(account, initial)
		c.Close()
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(p, 7161) != id || gameplay.Get(p, gameplay.Key(13005, id)) != 1 || gameplay.Get(p, gameplay.Key(8161, id)) != 1 {
			t.Fatal("wear changed ownership/inventory or did not persist")
		}
	}
	call(request(166001), true)
}
