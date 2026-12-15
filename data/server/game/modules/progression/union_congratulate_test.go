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

func TestUnionCongratulateRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	world := "congratulate-route-world"
	acc := "congratulate-route"
	makeRole := func() *storage.Role {
		r := user.Initial(acc)
		r.Set(gameplay.Key(2004, 116), 1)
		r.Set(gameplay.Key(1022, 102029), 1)
		return r
	}
	r, _ := st.LoadOrCreate(acc, makeRole)
	w := &storage.Role{Account: world, ID: 9000000000003, Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	raw, _ := json.Marshal(&gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{77: {ID: 77, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: r.Account}}}}})
	w.Data["unions"] = raw
	st.LoadOrCreate(world, func() *storage.Role { return w })
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	m.registerUnionCongratulate(reg, world)
	s := &message.Session{Account: acc, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, data any, success bool) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "unionCongratulate", Operation: op, Data: data})
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s %+v %v", op, out.Response, er)
		}
		return out
	}
	out := call("initiate", map[string]any{"tid": 1001}, true)
	if len(out.Pushes) != 3 {
		t.Fatal("missing full sync")
	}
	id := out.Response.Data.(map[string]any)["card"].(map[string]any)["congratulateId"].(string)
	again, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "unionCongratulate", Operation: "initiate", Data: map[string]any{"tid": 1001}})
	if er != nil || again.Response.Code != nil {
		t.Fatal("retry rejected")
	}
	call("initiate", map[string]any{"tid": 1001}, false)
	call("congratulate", map[string]any{"congratulateId": id}, false)
	call("markViewed", map[string]any{"ids": []any{id}}, true)
	call("participationCount", map[string]any{"congratulateIds": []any{id}}, true)
	call("participationCount", map[string]any{"congratulateIds": []any{id, id}}, false)
	call("settlement", map[string]any{"congratulateId": id}, false)
	now = now.Add(1200 * time.Second)
	call("settlement", map[string]any{"congratulateId": id}, true)
	call("settlement", map[string]any{"congratulateId": id}, false)
}
