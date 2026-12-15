package progression

import (
	"encoding/base64"
	"encoding/json"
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

func TestVoyageBuildRegisteredConsumer(t *testing.T) {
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
	const account = "voyage-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5033), true)
		r.Set(gameplay.Key(13005, 110195), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerVoyageBuild(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	for i, tc := range []struct {
		name, op string
		id       int64
		ok       bool
	}{{"enter", "enter", 850, true}, {"build", "usrHammer", 850, true}, {"invalid", "usrHammer", 851, false}} {
		out, err := reg.Dispatch(s, proto.Request{Sequence: int64(i + 1), Module: "voyage", Operation: tc.op, Data: map[string]any{"activityId": tc.id}})
		if err != nil || (out.Response.Code == nil) != tc.ok {
			t.Fatalf("%s %+v %v", tc.name, out, err)
		}
		raw, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames[tc.name] = base64.StdEncoding.EncodeToString(raw)
		if tc.ok {
			n := len(out.Pushes)
			if n < 2 || out.Pushes[n-2].OpCode != 12102 || out.Pushes[n-1].OpCode != 12103 || out.Pushes[n-1].Sequence != -3 {
				t.Fatal("missing score pushes")
			}
			frames[tc.name+"Pushes"] = out.Pushes
		}
	}
	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 850)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("FAST_VOYAGE_WIRE"); p != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
