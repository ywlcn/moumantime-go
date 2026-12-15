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

func TestSonOfGodsRegisteredConsumer(t *testing.T) {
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
	const account = "gods-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5057), true)
		r.Set(gameplay.Key(2004, 2040), true)
		for _, id := range []int64{1, 2} {
			if er := e.UnlockEgyptGod(r, id); er != nil {
				return er
			}
		}
		r.Set(gameplay.Key(13005, 101000), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerSonOfGods(reg)
	m.registerActivities(reg)
	m.registerActivityRankList(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	initial, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	frames["initial"] = initial

	seq := int64(0)
	call := func(name, module, op string, data any, ok bool) {
		seq++
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: module, Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s %+v %v", name, out, err)
		}
		raw, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames[name] = base64.StdEncoding.EncodeToString(raw)
	}
	call("enter", "sonofgods", "enter", nil, true)
	call("toggle", "sonofgods", "toggle", map[string]any{"rank": int64(601)}, true)
	call("cooldown", "sonofgods", "toggle", map[string]any{"rank": int64(602)}, false)
	now = now.Add(61 * time.Second)
	call("second", "sonofgods", "toggle", map[string]any{"rank": int64(602)}, true)
	call("unowned", "sonofgods", "toggle", map[string]any{"rank": int64(609)}, false)
	for rank := int64(601); rank <= 609; rank++ {
		call("rank"+fmt.Sprint(rank), "activity", "getRank", map[string]any{"activityId": int64(851), "rankTid": rank, "count": int64(100)}, true)
	}
	call("list", "rank", "list", map[string]any{"activityId": int64(851), "rankType": int64(602)}, true)
	call("state", "activity", "rankState", map[string]any{"activityId": int64(851), "rankType": int64(602)}, true)
	call("invalid", "sonofgods", "toggle", map[string]any{"rank": int64(610)}, false)

	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 851)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("FAST_GODS_WIRE"); p != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
