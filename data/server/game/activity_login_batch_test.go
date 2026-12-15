package game_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestActivityLoginDetailBatchIncludesEveryPublishedInstance(t *testing.T) {
	var store *storage.Store
	var err error
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		store, err = storage.OpenConfig(config)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time {
		return time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	}}
	account := fmt.Sprintf("activity-login-batch-%d", time.Now().UnixNano())
	role, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		for _, mod := range []int64{1003, 5019, 1010, 5031, 1009, 975, 1054, 5930, 8008, 5065, 8019} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		return engine.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	// This is exactly MActivity.onS2CMainConfigList's one-request shape.
	request := []any{}
	wanted := map[int64]bool{}
	for _, raw := range engine.ActivityMain(role) {
		id := raw.(map[string]any)["activityId"].(int64)
		request = append(request, map[string]any{"activityId": id, "md5": ""})
		wanted[id] = true
	}
	if len(request) <= 10 {
		t.Fatalf("fixture must cover the real login regression: %d", len(request))
	}
	registry := game.New(&message.Context{Store: store, Engine: engine, Initialize: user.Initial}).Registry
	session := &message.Session{Account: account, Authenticated: true}
	call := func(data []any) message.Result {
		t.Helper()
		out, err := registry.Dispatch(session, proto.Request{Sequence: 81, Module: "activity", Operation: "detailList", Data: data})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := call(request)
	if out.Response.Code != nil {
		t.Fatalf("all advertised activities must load together: %v", out.Response.Code)
	}
	for _, push := range out.Pushes {
		if push.OpCode != 1002 {
			continue
		}
		wire, err := msgpack.Marshal(push.Data)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Activities []struct {
				ID int64 `msgpack:"activityId"`
			} `msgpack:"activityDataList"`
		}
		if err = msgpack.Unmarshal(wire, &body); err != nil {
			t.Fatal(err)
		}
		for _, detail := range body.Activities {
			if !wanted[detail.ID] {
				t.Fatalf("unexpected or repeated detail %d", detail.ID)
			}
			delete(wanted, detail.ID)
		}
	}
	if len(wanted) != 0 {
		t.Fatalf("missing activity details: %v", wanted)
	}
	if call(append(request, request[0])).Response.Code == nil {
		t.Fatal("duplicate activity IDs must be refused")
	}
}
