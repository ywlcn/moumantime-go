package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestCastSwordRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	r, err := store.LoadOrCreate("sword-route", func() *storage.Role {
		r := user.Initial("sword-route")
		r.Set(gameplay.Key(2004, 8031), 1)
		r.Set(gameplay.Key(1023, 103000), 1)
		r.Set(gameplay.Key(5023, 103000), 1)
		r.Set(gameplay.Key(1023, 103001), 1)
		r.Set(gameplay.Key(5023, 103001), 1)
		return r
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).registerCastSword(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, args any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "castSword", Operation: op, Data: args})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	for _, op := range []string{"enter", "start", "move", "useItem", "gameEnd", "settle", "selectMate"} {
		if call(op, map[string]any{"activityId": 839, "bad": 1}).Response.Code == nil {
			t.Fatal("invalid fields", op)
		}
	}
	if call("enter", map[string]any{"activityId": 839}).Response.Code != nil {
		t.Fatal("enter")
	}
	if call("selectMate", map[string]any{"activityId": 839, "mateId": 103000}).Response.Code != nil {
		t.Fatal("mate")
	}
	if call("start", map[string]any{"activityId": 839}).Response.Code != nil {
		t.Fatal("start")
	}
	seq--
	if call("start", map[string]any{"activityId": 839}).Response.Code != nil {
		t.Fatal("start replay")
	}
	if call("selectMate", map[string]any{"activityId": 839, "mateId": 103001}).Response.Code != nil {
		t.Fatal("active mate selection")
	}
	seq--
	if call("selectMate", map[string]any{"activityId": 839, "mateId": 103001}).Response.Code != nil {
		t.Fatal("mate selection replay")
	}
	seq--
	if call("selectMate", map[string]any{"activityId": 839, "mateId": 103000}).Response.Code == nil {
		t.Fatal("changed mate replay accepted")
	}
	entered := call("enter", map[string]any{"activityId": 839})
	raw, _ := json.Marshal(entered.Response.Data)
	var view struct {
		Mate   int64 `json:"mateTid"`
		Entity struct {
			Mate int64 `json:"mateId"`
		} `json:"entity"`
	}
	if err := json.Unmarshal(raw, &view); err != nil || view.Mate != 103001 || view.Entity.Mate != 103001 {
		t.Fatal("mate selection projection", err, string(raw))
	}
	if call("move", map[string]any{"activityId": 839, "direction": 1.5}).Response.Code == nil {
		t.Fatal("fraction accepted")
	}
	if call("settle", map[string]any{"activityId": 839}).Response.Code == nil {
		t.Fatal("premature settle")
	}
	if call("enter", map[string]any{"activityId": 839}).Response.Code != nil {
		t.Fatal("query after refusal")
	}
}
