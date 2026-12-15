package game_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestFreeAdActivityTransactionAndReset(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792548000, 0)
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}, Initialize: user.Initial}
	reg := game.New(ctx).Registry
	s := &message.Session{Account: "free-ad", Authenticated: true}
	call := func(op string, data any, success bool) message.Result {
		t.Helper()
		wire, err := msgpack.Marshal(map[string]any{"": int64(1), "mod": "activity", "op": op, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		var q proto.Request
		if err = msgpack.Unmarshal(wire, &q); err != nil {
			t.Fatal(err)
		}
		out, err := reg.Dispatch(s, q)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s: %v %#v", op, err, out.Response.Code)
		}
		if _, err = msgpack.Marshal(out.Response); err != nil {
			t.Fatal(err)
		}
		return out
	}
	load := func() *storage.Role {
		r, err := ctx.Store.LoadOrCreate(s.Account, func() *storage.Role { return user.Initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	claim := func(id int64, tiers ...int64) map[string]any {
		return map[string]any{"activityId": id, "idList": tiers}
	}
	call("onAdView2", nil, false)
	_, err = store.Transaction(s.Account, func() *storage.Role { return user.Initial(s.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1054), 1)
		r.Set(gameplay.Key(2004, 5930), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{gameplay.FreeAdGiftID, gameplay.FreeAdWatchID} {
		call("detail", map[string]any{"activityId": id}, true)
	}
	call("onAdView2", nil, true) // no ad SDK, start request, receipt, or inventory cost
	before, _ := json.Marshal(load())
	call("getConditionRewards", claim(gameplay.FreeAdWatchID, 1, 2), false)
	after, _ := json.Marshal(load())
	if string(before) != string(after) {
		t.Fatal("failed batch changed persisted state")
	}
	for i := 0; i < 4; i++ {
		call("onAdView2", nil, true)
	}
	call("onAdView2", nil, false)
	call("getConditionRewards", claim(gameplay.FreeAdWatchID, 1, 1), false)
	out := call("getConditionRewards", claim(gameplay.FreeAdWatchID, 1, 2, 3), true)
	encoded, err := msgpack.Marshal(out.Response.Data)
	if err != nil {
		t.Fatal(err)
	}
	var award map[string]any
	if err = msgpack.Unmarshal(encoded, &award); err != nil {
		t.Fatal(err)
	}
	if award["ids"] == nil || award["counts"] == nil || award["award"] != nil {
		t.Fatal("client showAward requires direct ids/counts", award)
	}
	conditionRefreshes := 0
	for _, push := range out.Pushes {
		if push.OpCode == 1007 {
			conditionRefreshes++
		}
	}
	if conditionRefreshes != 1 {
		t.Fatal("missing client condition refresh")
	}
	for i := int64(1); i <= 3; i++ {
		call("onTriggerAdView", nil, true)
		call("onTriggerAdView", nil, true) // repeated preparation cannot skip a tier
		if i < 3 {
			call("getConditionRewards", claim(gameplay.FreeAdGiftID, i+1), false)
		}
		call("getConditionRewards", claim(gameplay.FreeAdGiftID, i), true)
	}
	call("onTriggerAdView", nil, false)
	ctx.Store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	call("getConditionRewards", claim(gameplay.FreeAdWatchID, 1), false)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != 60 || gameplay.Get(load(), 15063) != 5 {
		t.Fatal("rewards or cap lost on reopen")
	}
	now = now.Add(24 * time.Hour)
	call("onAdView2", nil, true)
	call("getConditionRewards", claim(gameplay.FreeAdWatchID, 1), true)
	if gameplay.Get(load(), 15063) != 1 || gameplay.Get(load(), gameplay.Key(13005, 101000)) != 70 {
		t.Fatal("daily reset or new reward failed")
	}
}
