package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestSnakeRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	r, err := store.LoadOrCreate("snake-route", func() *storage.Role {
		r := user.Initial("snake-route")
		r.Set(gameplay.Key(2004, 5204), 1)
		e.Grant(r, gameplay.NewAward(), 129004, 10)
		return r
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).registerSnake(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, args any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "snake", Operation: op, Data: args})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	for _, op := range []string{"enterPanel", "playStart", "playRestart", "playNextChapter", "playPause", "playResult", "playRevive", "getEvolutionReward", "sweep"} {
		if call(op, map[string]any{"activityId": 837, "extra": 1}).Response.Code == nil {
			t.Fatal("invalid fields", op)
		}
	}
	if call("enterPanel", map[string]any{"activityId": 837}).Response.Code != nil {
		t.Fatal("enter")
	}
	if call("playStart", map[string]any{"activityId": 837, "chapter": 1}).Response.Code != nil {
		t.Fatal("start")
	}
	saved, _ := store.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
	now = now.Add(time.Second)
	data := map[string]any{"activityId": 837, "chapter": 1, "token": gameplay.Get(saved, 12140), "result": 1, "deadType": nil, "processInfo": map[string]any{"direction": 1, "curGroupValue": 1, "reviveGot": 0, "helmetGot": 0, "reviveUse": 0, "helmetUse": 0}}
	if call("playResult", data).Response.Code != nil {
		t.Fatal("result")
	}
	seq--
	if call("playResult", data).Response.Code != nil {
		t.Fatal("replay")
	}
	seq--
	data["result"] = 0
	if call("playResult", data).Response.Code == nil {
		t.Fatal("fingerprint changed")
	}
	if call("enterPanel", map[string]any{"activityId": 837}).Response.Code != nil {
		t.Fatal("after refusal")
	}
}
