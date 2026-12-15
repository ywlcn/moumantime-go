package progression

import (
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFiveHillSocialNativeRouteAndReopen(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	world := "\x00system/five-hill/863/1"
	p := gameplay.FiveHillSocial{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, Members: map[int64]gameplay.FiveHillSocialMember{11: {Account: "reader", Team: 1}, 12: {Account: "teammate", Team: 1}}, Teams: map[int64][]int64{1: {11, 12}}, Requests: []gameplay.FiveHillHelpRequest{{AskedAt: 900, Info: gameplay.FiveHillFogInfo{PlayerID: 11, EndTime: 1100}}, {AskedAt: 950, Info: gameplay.FiveHillFogInfo{PlayerID: 12, EndTime: 1050}}}}
	_, err = st.Transaction(world, func() *storage.Role { return &storage.Role{ID: 9000000000863, Account: world} }, func(r *storage.Role) error {
		b, er := json.Marshal(p)
		r.Data = map[string]json.RawMessage{gameplay.FiveHillSocialKey: b}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Transaction("reader", func() *storage.Role { return user.Initial("reader") }, func(r *storage.Role) error { r.ID = 11; r.Set(1061, 1); r.Set(gameplay.Key(2004, 5037), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c := &message.Context{Store: st, Engine: &gameplay.Engine{Now: func() time.Time { return time.Unix(1000, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: c}).RegisterHandlers(reg)
	s := &message.Session{Account: "reader", RoleID: 11, Authenticated: true}
	fixture := map[string]any{}
	for _, op := range []string{"getTeamMateIdList", "getFogAssistList"} {
		q := proto.Request{Sequence: 1, Module: "fiveHill", Operation: op, Data: map[string]any{"activityId": int64(863)}}
		out, er := reg.Dispatch(s, q)
		if er != nil || out.Response.Code != nil {
			t.Fatal(out, er)
		}
		if len(out.Response.Changed) > 0 || len(out.Pushes) > 0 {
			t.Fatal("query mutated state")
		}
		wire, er := msgpack.Marshal(out.Response.Data)
		if er != nil {
			t.Fatal(er)
		}
		var decoded map[string]any
		if er = msgpack.Unmarshal(wire, &decoded); er != nil {
			t.Fatal(er)
		}
		fixture[op] = decoded
		q.Data.(map[string]any)["targetPlayerId"] = 21
		out, er = reg.Dispatch(s, q)
		if er != nil || out.Response.Code == nil {
			t.Fatal("foreign selector accepted")
		}
		delete(q.Data.(map[string]any), "targetPlayerId")
		s.RoleID = 12
		out, er = reg.Dispatch(s, q)
		if er != nil || out.Response.Code == nil {
			t.Fatal("wrong role accepted")
		}
		s.RoleID = 11
		out, er = reg.Dispatch(s, q)
		if er != nil || out.Response.Code != nil {
			t.Fatal("refusal broke session")
		}
	}
	if path := os.Getenv("FIVE_HILL_SOCIAL_FIXTURE_OUT"); path != "" {
		raw, _ := json.Marshal(fixture)
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
