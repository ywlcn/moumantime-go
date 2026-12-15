package progression

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestSeaGoldRechargePreviewReadOnly(t *testing.T) {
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
	r, err := store.LoadOrCreate("sea-preview", func() *storage.Role {
		r := user.Initial("sea-preview")
		r.Set(gameplay.Key(2004, 6141), 1)
		r.Set(gameplay.Key(2004, 6143), 1)
		return r
	})
	if err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		b, _ := os.ReadFile(filepath.Join(dir, f.Name()))
		before[f.Name()] = b
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg}}}).registerSeaTrade(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(data any) message.Result {
		t.Helper()
		out, er := reg.Dispatch(s, proto.Request{Sequence: 23, Module: "seaTrade", Operation: "getGoldFleetRechargeReward", Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	for _, bad := range []any{map[string]any{}, map[string]any{"count": 1}, int64(1)} {
		if call(bad).Response.Code == nil {
			t.Fatal("accepted invalid payload")
		}
	}
	want := &gameplay.Award{IDs: []int64{gameplay.Key(13005, 101000), gameplay.Key(13005, 171002), gameplay.Key(13005, 110232), gameplay.Key(13005, 110124), gameplay.Key(13005, 110178)}, Counts: []int64{3280, 1, 20, 500, 100}}
	for i := 0; i < 3; i++ {
		out := call(nil)
		if out.Response.Code != nil || !reflect.DeepEqual(out.Response.Data, want) || len(out.Response.Changed) > 0 || len(out.Pushes) > 0 {
			t.Fatalf("bad preview %+v", out)
		}
	}
	if dest := os.Getenv("SEA_RECHARGE_PREVIEW_OUTPUT"); dest != "" {
		b, _ := json.Marshal(want)
		if err = os.WriteFile(dest, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s.RoleID++
	if call(nil).Response.Code == nil {
		t.Fatal("accepted mismatched role")
	}
	s.RoleID--
	s.Authenticated = false
	if call(nil).Response.Code == nil {
		t.Fatal("accepted unauthenticated")
	}
	s.Authenticated = true
	row := cfg.Get("MallConfig", 140003810)
	old := row["reward"]
	row["reward"] = "171002=1|999999999=2"
	if call(nil).Response.Code == nil {
		t.Fatal("accepted invalid configuration")
	}
	row["reward"] = old
	s.Account = "missing-sea-preview"
	if call(nil).Response.Code == nil {
		t.Fatal("accepted missing role")
	}
	afterFiles, _ := os.ReadDir(dir)
	if len(afterFiles) != len(before) {
		t.Fatal("read created a role")
	}
	for _, f := range afterFiles {
		b, _ := os.ReadFile(filepath.Join(dir, f.Name()))
		if !reflect.DeepEqual(b, before[f.Name()]) {
			t.Fatal("query rewrote persisted state", f.Name())
		}
	}
}
