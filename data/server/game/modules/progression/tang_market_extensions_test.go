package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestTangMarketExtensionsNativeWireReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1900000000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer s.Close()
	account := fmt.Sprintf("tang-ext-wire-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 3150), 1)
		r.Set(gameplay.Key(1135, 901), 1160)
		r.Set(30135, (now+28800)/86400-8)
		r.Set(1025, now+1000)
		r.Set(gameplay.Key(2004, 403), 1)
		r.Set(gameplay.Key(1023, 103000), 1)
		r.Set(gameplay.Key(2023, 103000), cfg.Get("Mate", 103000).N("init_charm"))
		r.Set(gameplay.Key(14023, 103000), 100)
		if err := e.MateDerived(r); err != nil {
			return err
		}
		return e.TangMarketRefresh(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}, &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	wires := map[string]string{}
	save := func(k string, v any) {
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		wires[k] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, _ := r.Snapshot()
	save("peerInitialSnapshot", snap)
	call := func(key, op string, data any, want bool) {
		out, err := reg.Dispatch(a, proto.Request{Sequence: 101, Module: "tangMarket", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, err)
		}
		if want {
			save(key, out.Response)
		}
	}
	call("ad", "getAdAward", nil, true)
	call("allAd", "watchAllAd", nil, true)
	call("adReplay", "getAdAward", nil, false)
	call("badItem", "itemSettle", map[string]any{"count": 1.5}, false)
	call("item", "itemSettle", map[string]any{"count": int64(2)}, true)
	call("build", "autoUpgradeBuild", nil, true)
	call("art", "autoUpgradeMateArt", nil, true)
	call("star", "autoUpgradeStar", nil, true)
	changed, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changed)
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(r, 18135) != 2 || gameplay.Get(r, 9135) != 2 || gameplay.Get(r, 27135) == 0 || gameplay.Get(r, 16023) == 0 {
		t.Fatal("extension reopen mismatch", err)
	}
	snap, _ = r.Snapshot()
	save("peerRelogSnapshot", snap)
	raw, _ := json.MarshalIndent(wires, "", "  ")
	if err = os.WriteFile("../../../../artifacts/tang-market-extensions-wire.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
}
