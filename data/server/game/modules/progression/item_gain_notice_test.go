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

func TestItemGainNoticesCommittedAndFresh(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var store *storage.Store
	if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
		store, err = storage.OpenConfig(path)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg}, Initialize: user.Initial}
	s := &message.Session{Account: fmt.Sprintf("item-notice-%d", time.Now().UnixNano()), Authenticated: true}
	peer := &message.Session{Account: s.Account, Authenticated: true}
	grant := func(count int64) message.Result {
		t.Helper()
		out, err := ctx.Mutate(s, proto.Request{Module: "reward", Operation: "claim"}, func(r *storage.Role) (any, error) {
			r.Set(gameplay.Key(1320, 1), true)
			return nil, ctx.Engine.GrantPloy(r, gameplay.NewAward(), 123000, count)
		})
		if err != nil || out.Response.Code != nil {
			t.Fatal(out, err)
		}
		return out
	}
	first := grant(2)
	seen := map[int]int{}
	for _, p := range first.Pushes {
		seen[int(p.OpCode)]++
		if p.OpCode == 50050002 {
			var item gameplay.PloyInfo
			text, ok := p.Data.(string)
			if !ok || json.Unmarshal([]byte(text), &item) != nil || item.Tid != 123000 || item.LevelCntData[0].Count != 2 {
				t.Fatal("native JSON item", p)
			}
		}
	}
	if seen[6701] != 1 || seen[50050001] != 1 || seen[50050002] != 1 {
		t.Fatal(seen)
	}
	ctx.BroadcastResult(s, first.Pushes)
	grant(3) // Slow peer must receive current count 5, never stale count 2.
	for _, p := range ctx.Drain(peer) {
		if p.OpCode == 50050002 {
			var item gameplay.PloyInfo
			if json.Unmarshal([]byte(p.Data.(string)), &item) != nil || item.LevelCntData[0].Count != 5 {
				t.Fatal("stale gain", p)
			}
		}
	}
	if len(ctx.Drain(peer)) != 0 || len(ctx.Drain(&message.Session{Account: "other", Authenticated: true})) != 0 {
		t.Fatal("duplicate or account leak")
	}
	out, err := ctx.Mutate(s, proto.Request{Module: "reward"}, func(r *storage.Role) (any, error) {
		if err := ctx.Engine.GrantPloy(r, gameplay.NewAward(), 123000, 1); err != nil {
			return nil, err
		}
		return nil, gameplay.Deny("rollback fixture")
	})
	if err != nil || out.Response.Code == nil || len(out.Pushes) != 0 {
		t.Fatal("failed transaction emitted reward", out, err)
	}
	r, err := store.LoadOrCreate(s.Account, func() *storage.Role { return user.Initial(s.Account) })
	if err != nil {
		t.Fatal(err)
	}
	items, err := ctx.Engine.PloySnapshot(r)
	if err != nil || items[0].LevelCntData[0].Count != 5 {
		t.Fatal("reward rollback", items, err)
	}
}
