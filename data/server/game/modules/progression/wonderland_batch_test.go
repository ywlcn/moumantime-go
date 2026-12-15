package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestWonderlandBatchRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 20, 2, 0, 20, 0, time.UTC) }}
	acc := "batch-route"
	world := "batch-route-world"
	makeRole := func() *storage.Role {
		r := user.Initial(acc)
		r.Set(gameplay.Key(2004, 6160), 1)
		r.Set(gameplay.Key(2004, 116), 1)
		r.Set(1061, 1)
		r.Set(5015, 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		r.Set(gameplay.Key(13005, 101000), 1000)
		r.Set(gameplay.Key(13005, 170120), 10)
		return r
	}
	r, err := store.LoadOrCreate(acc, makeRole)
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	m.registerWonderlandFoundation(reg, world)
	m.registerWonderlandBatch(reg, world)
	m.registerActivityFramework(reg)
	s := &message.Session{Account: acc, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, data any, want bool) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "wonderland", Operation: op, Data: data})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, er)
		}
		return out
	}
	call("enterActivity", map[string]any{"activityId": 819}, true)
	call("move", map[string]any{"activityId": 819, "isLandId": 1, "position": map[string]any{"x": 25, "y": 15}}, true)
	pos := []any{}
	for _, xy := range [][2]int{{25, 14}, {24, 14}, {25, 13}, {26, 14}, {24, 13}, {26, 13}, {25, 12}, {24, 12}, {26, 12}} {
		pos = append(pos, map[string]any{"x": xy[0], "y": xy[1]})
	}
	req := map[string]any{"activityId": 819, "position": pos, "autoFlag": true}
	call("exploreBatch", req, false)
	seq++
	purchase, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "activity", Operation: "buyMall", Data: map[string]any{"activityId": 819, "mallId": 1, "count": 1}})
	if er != nil || purchase.Response.Code != nil {
		t.Fatalf("real currency fund route: %+v %v", purchase, er)
	}
	foundDetail := false
	for _, push := range purchase.Pushes {
		if push.OpCode == 1002 {
			foundDetail = true
		}
	}
	if !foundDetail {
		t.Fatal("fund purchase refresh missing")
	}
	r, _ = store.LoadOrCreate(acc, makeRole)
	if err = e.WonderlandHelperAllowed(r); err != nil {
		t.Fatal(err)
	}
	out := call("exploreBatch", req, true)
	if len(out.Pushes) != 1 || out.Pushes[0].OpCode != 1002 {
		t.Fatal("fund detail refresh missing")
	}
	before := seq
	again, err := reg.Dispatch(s, proto.Request{Sequence: before, Module: "wonderland", Operation: "exploreBatch", Data: req})
	if err != nil || again.Response.Code != nil {
		t.Fatal("route retry failed")
	}
	req["autoFlag"] = false
	call("exploreBatch", req, false)
	// Same Session receipt and paid auto event are both exercised.
	call("move", map[string]any{"activityId": 819, "isLandId": 1, "position": map[string]any{"x": 25, "y": 14}}, true)
	call("doEventChooseReward", map[string]any{"activityId": 819, "islandId": 1, "position": map[string]any{"x": 26, "y": 14}, "index": 0, "autoFlag": true}, true)
	auto := map[string]any{"activityId": 819, "position": map[string]any{"x": 25, "y": 15}, "autoFlag": true, "eventId": nil}
	call("explore", auto, false)
}
