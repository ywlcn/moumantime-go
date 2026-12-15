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

func TestTreasureHuntingRegisteredConsumer(t *testing.T) {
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
	const account = "hunting-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5052), true)
		r.Set(gameplay.Key(13005, 142102), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerTreasureHunting(reg)
	m.registerActivities(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	initial, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	frames["initial"] = initial

	seq := int64(0)
	call := func(name, op string, data map[string]any, ok bool) {
		seq++
		data["activity"] = int64(848)
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "treasurehunting", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s %+v %v", name, out, err)
		}
		raw, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames[name] = base64.StdEncoding.EncodeToString(raw)
		if ok {
			n := len(out.Pushes)
			if n == 0 || out.Pushes[n-1].OpCode != 2080001 {
				t.Fatal("missing state push")
			}
			raw, _ := msgpack.Marshal(out.Pushes[n-1])
			frames[name+"Push"] = base64.StdEncoding.EncodeToString(raw)
		}
	}

	detailRes, er := reg.Dispatch(s, proto.Request{Sequence: 1000, Module: "activity", Operation: "detailList", Data: []any{map[string]any{"activityId": int64(848)}}})
	if er != nil || detailRes.Response.Code != nil {
		t.Fatal(detailRes, er)
	}
	found := false
	for _, push := range detailRes.Pushes {
		if push.OpCode == 2080001 {
			raw, _ := msgpack.Marshal(push)
			frames["initialPush"] = base64.StdEncoding.EncodeToString(raw)
			found = true
		}
	}
	if !found {
		t.Fatal("missing original bootstrap")
	}
	call("locked", "pass", map[string]any{}, false)
	call("custom", "custom", map[string]any{"stage": int64(1), "index": int64(1)}, true)
	count := 0
	for i := 0; i < 32; i++ {
		r, _ = st.LoadOrCreate(account, maker)
		v, er := e.TreasureHuntingCondition(r)
		if er != nil {
			t.Fatal(er)
		}
		if v == 1 {
			break
		}
		call("fire"+fmt.Sprint(i), "fire", map[string]any{}, true)
		count++
	}
	frames["fires"] = count
	call("pass", "pass", map[string]any{}, true)
	call("invalid", "custom", map[string]any{"stage": int64(1), "index": int64(1)}, false)

	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 848)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("FAST_HUNTING_WIRE"); p != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

