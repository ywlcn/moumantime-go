package progression

import (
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
)

func TestKyotoRegisteredConsumer(t *testing.T) {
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
	account := "kyoto-native-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(5001, 29)
		if er := e.Sync(r); er != nil {
			return er
		}
		if gameplay.Get(r, gameplay.Key(2004, 5151)) == 0 {
			return fmt.Errorf("natural leader unlock missing")
		}
		r.Set(gameplay.Key(13005, 101000), 100)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerKyoto(reg)
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	seq := int64(0)
	call := func(name, op string, data map[string]any, want bool) {
		seq++
		data["activityId"] = int64(845)
		q := proto.Request{Sequence: seq, Module: "kyoto", Operation: op, Data: data}
		out, er := reg.Dispatch(session, q)
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", name, out.Response, er)
		}
		frames[name] = out.Response.Data
		if want && op == "shoot" {
			again, er := reg.Dispatch(session, q)
			if er != nil || again.Response.Code != nil {
				t.Fatal("replay", er)
			}
		}
	}
	call("enter", "enterActivity", map[string]any{}, true)
	call("unselected", "shoot", map[string]any{"area": int64(1), "cnt": int64(1)}, false)
	call("choose", "chooseReward", map[string]any{"area": int64(1), "reward": "101=1#102=2#103=1"}, true)
	call("beforeReset", "reset", map[string]any{"area": int64(1)}, false)
	call("shoot", "shoot", map[string]any{"area": int64(1), "cnt": int64(1)}, true)
	for i := 0; i < 8; i++ {
		call("last", "shoot", map[string]any{"area": int64(1), "cnt": int64(1)}, true)
	}
	call("rewards", "getReward", map[string]any{"area": int64(1)}, true)
	call("reset", "reset", map[string]any{"area": int64(1)}, true)
	call("bad", "shoot", map[string]any{"area": int64(1), "cnt": int64(1), "force": true}, false)
	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 845)
	if err != nil {
		t.Fatal(err)
	}
	code, push, err := (&gameplay.KyotoPush{Account: account}).Refresh(r)
	if err != nil || code != 217000 {
		t.Fatal(code, err)
	}
	frames["push"] = push
	raw, err := json.Marshal(frames)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("../../../../artifacts/fast-d-kyoto-candidate/wire.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
}
