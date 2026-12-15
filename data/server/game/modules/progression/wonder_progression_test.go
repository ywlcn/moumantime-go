package progression

import (
	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
)

func TestWonderProgressionTransaction(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	initial := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.Set(5001, 14)
		r.Set(gameplay.Key(2004, 157), 1)
		r.Set(7095, 1)
		r.Set(6095, 100)
		r.Set(8095, 2000)
		r.Set(gameplay.Key(13005, 100000), 3000)
		return r
	}
	r, err := store.LoadOrCreate("wonder-candidate", func() *storage.Role { return initial("wonder-candidate") })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Initialize: initial, Engine: &gameplay.Engine{Config: cfg}}}).registerWonderAppearance(reg)
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(op string, data any) message.Result {
		out, er := reg.Dispatch(session, proto.Request{Sequence: 17, Module: "wonder", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	for _, bad := range []any{nil, map[string]any{}, map[string]any{"tid": 1.5}, map[string]any{"tid": 1, "award": true}} {
		if call("getAchievementReward", bad).Response.Code == nil {
			t.Fatal("invalid accepted", bad)
		}
	}
	if call("popularityLvUp", map[string]any{}).Response.Code == nil {
		t.Fatal("unexpected payload accepted")
	}
	if out := call("popularityLvUp", nil); out.Response.Code != nil {
		t.Fatal(out.Response)
	}
	var wg sync.WaitGroup
	results := make(chan message.Result, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- call("getAchievementReward", map[string]any{"tid": int64(1)}) }()
	}
	wg.Wait()
	close(results)
	successes := 0
	for out := range results {
		if out.Response.Code != nil {
			continue
		}
		successes++
		b, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		var wire map[string]any
		if er = msgpack.Unmarshal(b, &wire); er != nil {
			t.Fatal(er)
		}
		a, ok := out.Response.Data.(*gameplay.Award)
		if !ok || len(a.IDs) == 0 {
			t.Fatal("not direct Award", out.Response.Data)
		}
		if wire["data"] == nil {
			t.Fatal("missing wire data", wire)
		}
	}
	if successes != 1 {
		t.Fatal("duplicate transaction", successes)
	}
	second, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	loaded, err := second.LoadOrCreate(r.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(9095, 1)) != 1 || gameplay.Get(loaded, 7095) != 2 {
		t.Fatal("persistence")
	}
	if call("getAchievementReward", map[string]any{"tid": 1}).Response.Code == nil {
		t.Fatal("repeat")
	}
}
