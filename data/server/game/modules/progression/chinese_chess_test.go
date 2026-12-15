package progression

import (
	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestChineseChessRoutesAndPush(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, _ := storage.New(t.TempDir())
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	r, err := store.Transaction("chess-route", func() *storage.Role { return user.Initial("chess-route") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5921), 1)
		return e.Grant(r, gameplay.NewAward(), 156001, 10)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).registerChineseChess(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, data map[string]any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "chineseChess", Operation: op, Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	for _, op := range []string{"syncUserData", "enter", "enterPractice", "move", "movePractice", "operate", "operatePractice"} {
		if call(op, map[string]any{"activityId": 840, "extra": 1}).Response.Code == nil {
			t.Fatal("extra field", op)
		}
	}
	out := call("syncUserData", map[string]any{"activityId": 840})
	found := false
	for _, p := range out.Pushes {
		if p.OpCode == 500 {
			found = true
		}
	}
	if out.Response.Code != nil || !found {
		t.Fatal("sync push", out)
	}
	out = call("enter", map[string]any{"activityId": 840})
	if out.Response.Code != nil {
		t.Fatal(out)
	}
	game := out.Response.Data.(map[string]any)["gameNo"]
	raw, err := msgpack.Marshal(out.Response)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err = msgpack.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	data := wire["data"].(map[string]any)
	pieces := []any{data["selfChess"]}
	pieces = append(pieces, data["chess"].([]any)...)
	pieces = append(pieces, data["nextChess"].([]any)...)
	for _, value := range pieces {
		piece := value.(map[string]any)
		for _, key := range []string{"x", "y", "chessNo", "chessId"} {
			if _, ok := piece[key]; !ok {
				t.Fatalf("missing chess wire key %s: %v", key, piece)
			}
		}
	}
	move := map[string]any{"activityId": 840, "x": 4, "y": 6, "isPowerOn": true}
	if out = call("move", move); out.Response.Code != nil {
		t.Fatal(out)
	}
	seq--
	if out = call("move", move); out.Response.Code != nil {
		t.Fatal("replay", out)
	}
	seq--
	if out = call("move", map[string]any{"activityId": 840, "x": 4, "y": 5, "isPowerOn": true}); out.Response.Code == nil {
		t.Fatal("fingerprint")
	}
	if out = call("operate", map[string]any{"activityId": 840, "type": 0, "gameNo": game}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if out.Response.Data.(map[string]any)["topRank"] != int64(1) {
		t.Fatal("settled score not ranked", out.Response.Data)
	}
	saved, _ := store.LoadOrCreate(r.Account, func() *storage.Role { return r })
	if gameplay.Get(saved, gameplay.Key(13005, 156001)) != 9 {
		t.Fatal("duplicate skill spend")
	}
	if out = call("enterPractice", map[string]any{"activityId": 840}); out.Response.Code != nil {
		t.Fatal(out)
	}
	practice := out.Response.Data.(map[string]any)["gameNo"]
	if out = call("operatePractice", map[string]any{"activityId": 840, "type": 0, "gameNo": practice}); out.Response.Code != nil {
		t.Fatal(out)
	}
}
