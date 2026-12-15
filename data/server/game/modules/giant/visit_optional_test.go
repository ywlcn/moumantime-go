package giant

import (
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

func TestVisitOptionalFreeAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			return storage.OpenConfig(p)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	account := fmt.Sprintf("visit-optional-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		r.Set(1007, 2)
		r.Set(13902004, 1)
		r.Set(1030, 1201)
		r.Set(11013013005, 20)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Engine: &gameplay.Engine{Config: cfg}, Store: s, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sess := &message.Session{Account: account, Authenticated: true}
	for _, data := range []map[string]any{{"chapter": int64(1), "count": int64(1)}, {"chapter": int64(1), "count": int64(5), "isFree": nil}} {
		out, er := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: "giant", Operation: "visit", Data: data})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("visit: %v %+v", er, out.Response.Code)
		}
	}
	before, _ := s.LoadOrCreate(account, nil)
	if gameplay.Get(before, 11013013005) != 14 || gameplay.Get(before, 1092) != 6 {
		t.Fatal("visit consumption/counter mismatch")
	}
	out, err := reg.Dispatch(sess, proto.Request{Sequence: 2, Module: "giant", Operation: "visit", Data: map[string]any{"chapter": int64(1), "count": int64(1), "isFree": "false"}})
	if err != nil || out.Response.Code == nil {
		t.Fatal("invalid boolean accepted")
	}
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.LoadOrCreate(account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(after, 11013013005) != 14 || gameplay.Get(after, 1092) != 6 || len(after.Attributes) < len(before.Attributes) {
		t.Fatal("visit rewards lost after reload")
	}
}
