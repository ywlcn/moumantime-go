package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

func TestSongTradeRoutesActualWireTwoWindowsAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := open()
	defer store.Close()
	account := fmt.Sprintf("song-market-wire-%d", time.Now().UnixNano())
	role, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5901), 1)
		r.Set(gameplay.Key(2004, 5908), 1)
		return e.Grant(r, gameplay.NewAward(), 154002, 10000)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}, &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	wires := map[string]string{}
	call := func(key, op string, data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(a, proto.Request{Sequence: 83, Module: "songDynasty", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %+v %v", op, out.Response, err)
		}
		if want {
			raw, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[key] = base64.StdEncoding.EncodeToString(raw)
		}
		return out
	}
	args := func(id, count int64) map[string]any {
		return map[string]any{"goods": []any{id}, "counts": []any{count}}
	}
	call("buy", "buyGoods", args(66, 10), true)
	for i, peer := range []*message.Session{a, b} {
		changed, err := ctx.PollChanges(peer)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := msgpack.Marshal(changed)
		wires[fmt.Sprintf("peer%dBuyChanged", i)] = base64.StdEncoding.EncodeToString(raw)
	}
	call("duplicate", "buyGoods", map[string]any{"goods": []any{int64(66), int64(66)}, "counts": []any{int64(1), int64(1)}}, false)
	call("fraction", "buyGoods", map[string]any{"goods": []any{int64(66)}, "counts": []any{1.5}}, false)
	call("clientPrice", "sellGoods", map[string]any{"goods": []any{int64(19)}, "counts": []any{int64(1)}, "price": 999999}, false)
	call("sell", "sellGoods", args(19, 4), true)
	for i, peer := range []*message.Session{a, b} {
		changed, err := ctx.PollChanges(peer)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := msgpack.Marshal(changed)
		wires[fmt.Sprintf("peer%dSellChanged", i)] = base64.StdEncoding.EncodeToString(raw)
	}
	reopen := open()
	defer reopen.Close()
	saved, err := reopen.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || gameplay.Get(saved, gameplay.Key(13005, 154034)) != 6 || gameplay.Get(saved, gameplay.Key(13005, 154002)) != 6544 || gameplay.Get(saved, 11164) != 90 || gameplay.Get(saved, gameplay.Key(31164, 154034)) != 3456 {
		t.Fatal("market assets/cost basis missing after reopen", err)
	}
	if path := os.Getenv("SHIGUANG_SONG_TRADE_WIRE"); path != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
