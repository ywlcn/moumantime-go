package progression

import (
	"encoding/base64"
	"encoding/json"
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

func TestFiveHillGiftsNativeRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	begin := int64(1792972800)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(begin+60, 0) }}
	account := "stage2-a-five-hill-route"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(1061, 1); r.Set(gameplay.Key(2004, 5037), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	p := gameplay.FiveHillGifts{Begin: begin, End: begin + 86400, ShowEnd: begin + 172800, Server: 1, EnergyItem: 137012, EnergyCount: 1, Offers: map[int64]bool{140003432: false}, Members: map[int64]gameplay.FiveHillGiftMember{r.ID: {Account: account, Union: 88}}, Purchases: []gameplay.FiveHillGiftPurchase{{PlayerID: r.ID, Union: 88, MallID: 140003432}}}
	_, err = st.Transaction("\x00system/five-hill/863/1", func() *storage.Role {
		return &storage.Role{ID: 9000000000863, Account: "\x00system/five-hill/863/1", Attributes: map[string]any{}}
	}, func(w *storage.Role) error {
		b, er := json.Marshal(p)
		if er != nil {
			return er
		}
		w.Data = map[string]json.RawMessage{"five-hill:gifts:863": b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerFiveHillGifts(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	events := []map[string]any{}
	call := func(op string, seq int64, refuse bool) {
		t.Helper()
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fiveHill", Operation: op, Data: map[string]any{"activityId": int64(863)}})
		if er != nil {
			t.Fatal(er)
		}
		if (out.Response.Code != nil) != refuse {
			t.Fatal(op, out.Response)
		}
		b, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		events = append(events, map[string]any{"operation": op, "response": base64.StdEncoding.EncodeToString(b), "refused": refuse})
	}
	call("getMallBuyMemberInfo", 1, false)
	call("getUnionEnergy", 2, false)
	replay, err := reg.Dispatch(s, proto.Request{Sequence: 2, Module: "fiveHill", Operation: "getUnionEnergy", Data: map[string]any{"activityId": int64(863)}})
	if err != nil || replay.Response.Code != nil {
		t.Fatal("gift replay", replay, err)
	}
	call("getUnionEnergy", 3, true)
	r, err = st.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 137012)) != 1 {
		t.Fatal("energy not persisted")
	}
	if p := os.Getenv("FIVE_HILL_WIRE_OUT"); p != "" {
		b, er := json.Marshal(events)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
