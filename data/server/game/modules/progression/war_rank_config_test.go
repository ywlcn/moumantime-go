package progression

import (
	"encoding/json"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestWarRankConfigRegistered(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.Transaction("rank-cfg", func() *storage.Role { return user.Initial("rank-cfg") }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5006), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: s, Engine: &gameplay.Engine{Config: cfg}, Initialize: user.Initial}}
	m.registerWarRankConfig(reg)
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	for _, data := range []any{map[string]any{"tier": int64(1)}, map[string]any{"tier": int64(2)}, map[string]any{"tier": "1"}, map[string]any{"tier": int64(1), "extra": true}} {
		v, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "war", Operation: "getRankCfg", Data: data})
		if er != nil {
			t.Fatal(er)
		}
		obj := data.(map[string]any)
		if len(obj) == 1 && obj["tier"] == int64(1) {
			if v.Response.Code != nil {
				t.Fatal(v.Response.Code)
			}
			raw, er := json.Marshal(v.Response)
			if er != nil {
				t.Fatal(er)
			}
			if er = os.WriteFile("../../../../artifacts/fast-a-candidate/rank-config-wire.json", raw, 0600); er != nil {
				t.Fatal(er)
			}
		} else if v.Response.Code == nil {
			t.Fatal("invalid query accepted")
		}
	}
}
