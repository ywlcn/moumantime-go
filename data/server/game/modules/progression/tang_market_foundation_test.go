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

func TestTangMarketFoundationOriginalWirePeersAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("tang-wire-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	role, err := s.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 3150), 1)
		r.Set(gameplay.Key(1023, 103000), 1)
		r.Set(gameplay.Key(2023, 103000), cfg.Get("Mate", 103000).N("init_charm"))
		if err := e.MateDerived(r); err != nil {
			return err
		}
		if err := e.Grant(r, gameplay.NewAward(), 110245, 100000); err != nil {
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
	a, b := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}, &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	wires := map[string]string{}
	save := func(k string, v any) {
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		wires[k] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, _ := role.Snapshot()
	save("peerInitialSnapshot", snap)
	call := func(k, op string, data any, want bool) {
		res, err := reg.Dispatch(a, proto.Request{Sequence: 101, Module: "tangMarket", Operation: op, Data: data})
		if err != nil || (res.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, res.Response, err)
		}
		if want {
			save(k, res.Response)
		}
	}
	call("bad", "upgradeBuild", map[string]any{"tid": 999999}, false)
	call("unlock", "upgradeBuild", map[string]any{"tid": 901}, true)
	call("pub", "upgradePublicize", map[string]any{"tid": 901}, true)
	call("train", "upgradeTrain", map[string]any{"tid": 901}, true)
	call("appoint", "appointMate", map[string]any{"tidList": []any{int64(9011)}, "mateList": []any{int64(103000)}}, true)
	call("guide", "guideSettle", nil, true)
	call("guideDuplicate", "guideSettle", nil, false)
	now += 3600
	call("preview", "preSettle", nil, true)
	call("settle", "settle", nil, true)
	for i := 0; i < 4; i++ {
		call(fmt.Sprintf("upgrade%d", i), "upgradeBuild", map[string]any{"tid": 901}, true)
	}
	call("star", "upgradeStar", nil, true)
	changed, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changed)
	other := open()
	defer other.Close()
	saved, err := other.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(1135, 901)) != 5 || gameplay.Get(saved, 27135) != 1 || gameplay.Get(saved, gameplay.Key(14023, 103000)) <= 0 {
		t.Fatal("foundation or experience not saved", err)
	}
	snap, _ = saved.Snapshot()
	save("peerRelogSnapshot", snap)
	if p := os.Getenv("SHIGUANG_TANG_MARKET_WIRE"); p != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
