package progression

import (
	"encoding/json"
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

func TestLionTreasureRegisteredConsumer(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	account := "lion-native-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(5001, 12)
		r.Set(gameplay.Key(13005, 101000), 100)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(2004, 3005)) == 0 {
		t.Fatal("natural level unlock")
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerLionTreasure(reg, "lion-wire-world")
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	seq := int64(0)
	call := func(name, op string, data map[string]any, want bool) {
		seq++
		data["activityId"] = int64(844)
		q := proto.Request{Sequence: seq, Module: "lionTreasure", Operation: op, Data: data}
		out, er := reg.Dispatch(session, q)
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", name, out.Response, er)
		}
		frames[name] = out.Response.Data
		if want && op == "draw" {
			again, er := reg.Dispatch(session, q)
			if er != nil || again.Response.Code != nil {
				t.Fatal("replay", er)
			}
		}
	}
	call("first", "firstEnter", map[string]any{}, true)
	call("earlyBatch", "setBatchDraw", map[string]any{"flag": true}, false)
	call("unselected", "draw", map[string]any{"times": int64(1)}, false)
	call("select", "selectRareAward", map[string]any{"rareIndex": int64(0)}, true)
	for i := 0; i < 10; i++ {
		call("draw", "draw", map[string]any{"times": int64(1)}, true)
	}
	call("batch", "setBatchDraw", map[string]any{"flag": true}, true)
	call("select2", "selectRareAward", map[string]any{"rareIndex": int64(1)}, true)
	call("draw10", "draw", map[string]any{"times": int64(10)}, true)
	call("view", "view", map[string]any{}, true)
	call("badFlag", "setBatchDraw", map[string]any{"flag": int64(1)}, false)
	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 844)
	if err != nil {
		t.Fatal(err)
	}
	frames["pushes"] = m.Context.Drain(session)
	frames["attributes"], err = r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(frames)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("../../../../artifacts/fast-d-lion-candidate/wire.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
}
