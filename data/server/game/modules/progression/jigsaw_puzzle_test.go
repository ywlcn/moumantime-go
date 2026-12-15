package progression

import (
	"encoding/base64"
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

	"github.com/vmihailenco/msgpack/v5"
)

func TestJigsawPuzzleRegisteredConsumer(t *testing.T) {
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
	const account = "jigsaw-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8032), true)
		r.Set(gameplay.Key(13005, 105004), 3)
		return e.JigsawPuzzleProject(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerJigsawPuzzle(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	initial, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	frames["initial"] = initial
	for i, tc := range []struct {
		name string
		data any
		ok   bool
	}{
		{"valid", map[string]any{"activityId": gameplay.JigsawPuzzleActivityID, "indexId": int64(25)}, true},
		{"repeat", map[string]any{"activityId": gameplay.JigsawPuzzleActivityID, "indexId": int64(25)}, false},
		{"outside", map[string]any{"activityId": gameplay.JigsawPuzzleActivityID, "indexId": int64(26)}, false},
		{"invalid", map[string]any{"activityId": gameplay.JigsawPuzzleActivityID, "indexId": "1"}, false},
	} {
		out, er := reg.Dispatch(s, proto.Request{Sequence: int64(i + 1), Module: "jigsawPuzzle", Operation: "activate", Data: tc.data})
		if er != nil || (out.Response.Code == nil) != tc.ok {
			t.Fatalf("%s %+v %v", tc.name, out.Response, er)
		}
		b, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		frames[tc.name] = base64.StdEncoding.EncodeToString(b)
	}
	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := e.GenericActivityDetail(r, gameplay.JigsawPuzzleActivityID)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"] = detail
	if dest := os.Getenv("FAST_JIGSAW_WIRE"); dest != "" {
		b, er := json.Marshal(frames)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(dest, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
