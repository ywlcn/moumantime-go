package progression

import (
	"encoding/json"
	"reflect"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFourSeaNativeMerchantGiftUseReplayAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792980300, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	account := "four-sea-native-merchant"
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, initial, func(r *storage.Role) error {
		r.ID = 92003
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 2066), 1)
		r.Set(62099, 100000)
		r.Set(gameplay.Key(13005, 101000), 150)
		r.Set(gameplay.Key(13005, 125012), 5)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(module, op string, args map[string]any, ok bool) proto.Request {
		t.Helper()
		seq++
		args["activityId"] = int64(866)
		q := proto.Request{Sequence: seq, Module: module, Operation: op, Data: args}
		out, err := reg.Dispatch(s, q)
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s: %v %+v", op, err, out.Response)
		}
		return q
	}
	load := func() *storage.Role {
		r, err := st.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	get := func(kind, id int64) int64 { return gameplay.Get(load(), gameplay.Key(kind, id)) }
	call("fourSea", "enterAct", map[string]any{}, true)
	call("fourSea", "playerOpenBox", map[string]any{"boxId": int64(1), "count": int64(1)}, false)
	// The third real exploration always produces a completed discovery.
	for i := 0; i < 3; i++ {
		call("fourSea", "explore", map[string]any{"useCnt": int64(0)}, true)
		call("fourSea", "executeExplore", map[string]any{}, true)
	}
	if get(11125, 1) < 1 || get(11125, 2) < 1 {
		t.Fatal("no real discovered merchants")
	}
	_, err = st.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 125012), 0)
		r.Set(gameplay.Key(13005, 125013), 0)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(load())
	call("fourSea", "playerOpenBox", map[string]any{"boxId": int64(1), "count": int64(1)}, false)
	after, _ := json.Marshal(load())
	if !reflect.DeepEqual(before, after) {
		t.Fatal("insufficient envoy mutated persisted state")
	}
	call("activity", "buyMall", map[string]any{"mallId": int64(111), "count": int64(3)}, true)
	if get(13005, 101000) != 0 || get(13005, 125012) != 6 || get(13005, 125013) != 3 {
		t.Fatal("purchased envoy gift missing")
	}
	for kind := int64(1); kind <= 2; kind++ {
		available, stock, boxes := get(11125, kind), get(13005, 125011+kind), get(13005, 125018)
		q := call("fourSea", "playerOpenBox", map[string]any{"boxId": kind, "count": available}, true)
		if get(11125, kind) != 0 || get(13005, 125011+kind) != stock-available || get(13005, 125018) != boxes+available {
			t.Fatal("native merchant settlement mismatch", kind)
		}
		before, _ = json.Marshal(load())
		out, err := reg.Dispatch(s, q)
		if err != nil || out.Response.Code != nil {
			t.Fatal("receipt replay", err)
		}
		after, _ = json.Marshal(load())
		if !reflect.DeepEqual(before, after) {
			t.Fatal("replay spent or granted twice")
		}
		call("fourSea", "playerOpenBox", map[string]any{"boxId": kind, "count": int64(1)}, false)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = st
	s = &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call("fourSea", "enterAct", map[string]any{}, true)
	call("fourSea", "playerOpenBox", map[string]any{"boxId": int64(1), "count": int64(1)}, false)
	coins, boxes := get(13005, 100000), get(13005, 125018)
	call("fourSea", "playerOpenBox", map[string]any{"boxId": int64(125018), "count": int64(1)}, true)
	if get(13005, 100000) != coins+100 || get(13005, 125018) != boxes-1 {
		t.Fatal("legacy inventory box compatibility")
	}
}
