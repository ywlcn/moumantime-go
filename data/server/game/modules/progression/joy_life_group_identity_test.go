package progression

import (
	"reflect"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestJoyLifeGroupConfiguredIdentityRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	custom, err := serveridentity.New(77, 9, []int64{77, 88})
	if err != nil {
		t.Fatal(err)
	}
	for _, identity := range []serveridentity.Config{{}, custom} {
		t.Run(identityName(identity), func(t *testing.T) {
			e := &gameplay.Engine{Config: cfg, Identity: identity, Now: func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }}
			st, err := storage.New(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			init := func(account string) *storage.Role {
				r := user.Initial(account)
				r.Set(1061, identity.ServerID())
				r.Set(gameplay.Key(2004, 5150), 1)
				return r
			}
			r, err := st.LoadOrCreate("group-identity", func() *storage.Role { return init("group-identity") })
			if err != nil {
				t.Fatal(err)
			}
			s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
			reg := message.NewRegistry()
			(&Module{Context: &message.Context{Store: st, Engine: e, Initialize: init}}).RegisterHandlers(reg)
			seq := int64(0)
			for _, id := range []uint16{814, 816, 817} {
				for _, data := range []any{id, map[string]any{"activityId": id}} {
					seq++
					out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "activity", Operation: "getGroupInfo", Data: data})
					if err != nil || out.Response.Code != nil {
						t.Fatal(id, out.Response, err)
					}
					group := out.Response.Data.(map[string]any)
					if gameconfig.Number(group["groupId"]) != identity.GroupID() || !reflect.DeepEqual(group["serverList"], identity.ServerList()) {
						t.Fatalf("activity %d wrong group: %+v", id, group)
					}
					group["serverList"].([]int64)[0] = 999
				}
				seq++
				bad, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "activity", Operation: "getGroupInfo", Data: map[string]any{"activityId": id, "groupId": identity.GroupID()}})
				if err != nil || bad.Response.Code == nil {
					t.Fatal("client-supplied group unexpectedly accepted", err)
				}
			}
		})
	}
}

func identityName(c serveridentity.Config) string {
	if c.ServerID() == 1 {
		return "default"
	}
	return "configured"
}
