package progression

import (
	"encoding/json"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestSeaBotRegisteredConsumer(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	name := "sea-bot-consumer"
	r, err := st.Transaction(name, func() *storage.Role { return user.Initial(name) }, func(r *storage.Role) error {
		r.Set(5001, 29)
		// Existing eligible sea account fixture; natural Mod6141 progression is outside this route.
		r.Set(gameplay.Key(2004, 6141), true)
		r.Set(gameplay.Key(1022, 102001), true)
		r.Set(gameplay.Key(1024, 1), 102001)
		r.Set(gameplay.Key(10022, 102001), 1000000000)
		r.Set(gameplay.Key(11022, 102001), 1000000000)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(2004, 6141)) == 0 {
		t.Fatal("eligible fixture lost module")
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerSeaTrade(reg)
	session := &message.Session{Account: name, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	frames := map[string]any{}
	call := func(label, op string, data any, want bool) message.Result {
		seq++
		q := proto.Request{Sequence: seq, Module: "seaTrade", Operation: op, Data: data}
		out, er := reg.Dispatch(session, q)
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", label, out.Response, er)
		}
		frames[label] = out.Response.Data
		if want && op == "fight" {
			again, er := reg.Dispatch(session, q)
			if er != nil || again.Response.Code != nil {
				t.Fatal("fight receipt replay", er)
			}
		}
		return out
	}
	call("unproduced", "getBotFightTeamInfo", map[string]any{"uuid": "sea-bot-1-1"}, false)
	call("beforeTutorial", "getMatchList", nil, true)
	tutorial := call("tutorial", "pveFight", nil, true)
	if !tutorial.Response.Data.(map[string]any)["fightResult"].(battle.Result).Win {
		t.Fatal("tutorial actual loss")
	}
	list := call("match", "getMatchList", nil, true)
	bots := list.Response.Data.(map[string]any)["list"].([]*gameplay.SeaMatch)
	if len(bots) != 1 || bots[0].BotName == "" {
		t.Fatal("bot absent")
	}
	bot := bots[0]
	info := call("info", "getBotFightTeamInfo", map[string]any{"uuid": bot.UUID}, true)
	if len(info.Response.Changed) != 0 {
		t.Fatal("query changed actor")
	}
	call("record", "shipRecord", map[string]any{"uuid": bot.UUID}, true)
	call("fight", "fight", map[string]any{"uuid": bot.UUID, "targetPlayerId": bot.PlayerID, "teamType": int64(5), "unionId": nil}, true)
	call("wrongRobot", "fight", map[string]any{"uuid": bot.UUID, "targetPlayerId": bot.PlayerID - 1, "teamType": int64(5)}, false)
	call("badQuery", "getBotFightTeamInfo", map[string]any{"uuid": bot.UUID, "power": 999}, false)
	call("battleHistory", "getBattleRecord", nil, true)
	raw, err := json.Marshal(frames)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("../../../../artifacts/fast-mid-seabot-candidate/wire.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
}
