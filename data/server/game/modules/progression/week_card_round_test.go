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

func TestWeekCardOriginalConsumerWireAndStrictRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var store *storage.Store
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		store, err = storage.OpenConfig(config)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 19, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(gameplay.Key(2004, 1009), 1)
		return r
	}
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerActivityFramework(reg)
	m.registerWeekCardRound(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	s := &message.Session{Account: fmt.Sprintf("free-week-wire-%d", time.Now().UnixNano()), Authenticated: true}
	peer := &message.Session{Account: s.Account, Authenticated: true}
	r, err := store.Transaction(s.Account, func() *storage.Role { return initial(s.Account) }, func(r *storage.Role) error { return e.GenericActivityObserve(r) })
	if err != nil {
		t.Fatal(err)
	}
	first, err := e.GenericActivityDetail(r, 810)
	if err != nil {
		t.Fatal(err)
	}
	events := []any{}
	var buys int64
	call := func(module, op string, data map[string]any, valid bool) {
		t.Helper()
		out, er := reg.Dispatch(s, proto.Request{Sequence: 61, Module: module, Operation: op, Data: data})
		if er != nil {
			t.Fatal(er)
		}
		if (out.Response.Code == nil) != valid {
			t.Fatal(module, op, out.Response)
		}
		if !valid {
			return
		}
		if op == "buyMall" {
			buys++
		}
		foundPlayer := false
		for _, push := range out.Pushes {
			if push.OpCode != 1009 {
				continue
			}
			data := push.Data.(map[string]any)
			id, _ := message.Integer(data["activityId"])
			var player struct {
				XY struct {
					Value int64 `json:"progressValue"`
				} `json:"xyFundPlayerDataMsg"`
			}
			if err := json.Unmarshal([]byte(data["playerData"].(string)), &player); err != nil || id != 810 || player.XY.Value != buys {
				t.Fatal("live weekly player progress missing or stale", data)
			}
			foundPlayer = true
		}
		if !foundPlayer {
			t.Fatal("weekly mutation omitted original 1009 consumer")
		}
		frames := []string{}
		for _, push := range append(out.Pushes, ctx.Drain(peer)...) {
			b, err := msgpack.Marshal(push)
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, base64.StdEncoding.EncodeToString(b))
		}
		b, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		events = append(events, map[string]any{"module": module, "operation": op, "request": data, "response": base64.StdEncoding.EncodeToString(b), "frames": frames})
	}
	call("weekCard", "weekCardRoundReward", map[string]any{"activityId": int64(810)}, false)
	call("weekCard", "weekCardRoundReward", map[string]any{"activityId": int64(810), "progress": int64(999)}, false)
	call("weekCard", "weekCardRoundReward", map[string]any{"activityId": 810.5}, false)
	call("weekCard", "weekCardRoundReward", map[string]any{"activityId": int64(1)}, false)
	for _, id := range []int64{1, 2, 3, 4} {
		call("activity", "buyMall", map[string]any{"activityId": int64(810), "mallId": id, "count": int64(1)}, true)
	}
	for n := 0; n < 2; n++ {
		call("weekCard", "weekCardRoundReward", map[string]any{"activityId": int64(810)}, true)
	}
	call("weekCard", "weekCardRoundReward", map[string]any{"activityId": int64(810)}, false)
	for n := 0; n < 3; n++ {
		now = now.Add(24 * time.Hour)
		call("activity", "buyMall", map[string]any{"activityId": int64(810), "mallId": int64(1), "count": int64(1)}, true)
	}
	call("weekCard", "weekCardRoundReward", map[string]any{"activityId": int64(810)}, true)
	if output := os.Getenv("SHIGUANG_WEEK_CARD_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(map[string]any{"initial": first, "events": events}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
