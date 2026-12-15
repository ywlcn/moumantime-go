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

func TestRocketExploreRegisteredConsumer(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const account = "rocket-consumer"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8034), true)
		r.Set(1061, 1)
		r.Set(5001, 4)
		if er := e.Grant(r, gameplay.NewAward(), 182001, 2); er != nil {
			return er
		}
		return e.RocketRecordMakeScore(r, 10)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, makeEnd, _, _ := e.RocketWindow()
	now = time.Unix(makeEnd+1, 0)
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerRocketExplore(reg)
	m.registerActivityRankList(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{"roleId": r.ID}
	seq := int64(0)
	call := func(name, op string, a map[string]any, ok bool) any {
		seq++
		a["activityId"] = gameplay.RocketActivityID
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "rocketExplore", Operation: op, Data: a})
		if er != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s %+v %v", name, out.Response, er)
		}
		b, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		frames[name] = base64.StdEncoding.EncodeToString(b)
		return out.Response.Data
	}
	call("enter", "enter", map[string]any{}, true)
	call("heartbeat", "heartBeat", map[string]any{}, true)
	data := call("launch", "launchShip", map[string]any{"itemId": int64(182001)}, true).(map[string]any)
	planet := data["planet"].(map[string]any)["planetId"]
	call("player", "playerInfo", map[string]any{"targetPlayerIdList": []any{r.ID}}, true)
	call("planet", "planetInfo", map[string]any{"planetId": planet, "settlerCount": int64(0)}, true)
	call("settle", "settlePlanet", map[string]any{"planetId": planet}, true)
	call("duplicate", "settlePlanet", map[string]any{"planetId": planet}, false)
	call("pioneer", "claimPioneerAward", map[string]any{"targetPlayerId": r.ID}, true)
	call("empire", "setEmpire", map[string]any{"empireName": "测试帝国", "empireMotto": "探索星空", "empireFlagId": int64(1)}, true)
	call("map", "galaxyMap", map[string]any{}, true)
	for _, rank := range []int64{2810, 2811, 2812} {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "rank", Operation: "list", Data: map[string]any{"activityId": gameplay.RocketActivityID, "rankType": rank, "bigRankType": int64(0)}})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("rank %d: %+v %v", rank, out, er)
		}
		b, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		frames[fmt.Sprintf("rank%d", rank)] = base64.StdEncoding.EncodeToString(b)
	}
	call("leave", "leave", map[string]any{}, true)
	call("invalid", "enter", map[string]any{"extra": int64(1)}, false)
	call("unsafe", "launchShip", map[string]any{"itemId": int64(9007199254740992)}, false)
	if p := os.Getenv("FAST_ROCKET_EXPLORE_WIRE"); p != "" {
		b, er := json.Marshal(frames)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
