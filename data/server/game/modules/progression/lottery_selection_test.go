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

func TestLotterySelectionRegisteredConsumerFrames(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC) }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const account = "lottery-selection-wire"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := store.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5150), true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerJoyLifeSkyTreasure(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]string{}
	for i, tc := range []struct {
		name string
		data any
		ok   bool
	}{
		{"valid", map[string]any{"activityId": int64(817), "type": int64(8)}, true},
		{"unpublished", map[string]any{"activityId": int64(817), "type": int64(1)}, false},
		{"malformed", map[string]any{"activityId": int64(817), "type": "8"}, false},
		{"unknown", map[string]any{"activityId": int64(999), "type": int64(8)}, false},
		{"retry", map[string]any{"activityId": int64(817), "type": int64(8)}, true},
	} {
		out, err := reg.Dispatch(s, proto.Request{Sequence: int64(i + 1), Module: "lottery", Operation: "selectType", Data: tc.data})
		if err != nil || (out.Response.Code == nil) != tc.ok {
			t.Fatalf("%s: %+v %v", tc.name, out.Response, err)
		}
		buf, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames[tc.name] = base64.StdEncoding.EncodeToString(buf)
	}
	if dest := os.Getenv("FAST_LOTTERY_WIRE"); dest != "" {
		buf, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
