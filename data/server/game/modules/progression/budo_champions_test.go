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

func TestBudoChampionsNativeRoutes(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := "\x00system/budo/864/1"
	p := gameplay.BudoChampionsArchive{Server: 1, Sessions: map[int64]gameplay.BudoChampionSession{4: {CompletedAt: 900, Readers: map[int64]string{11: "reader"}, Champions: []gameplay.BudoChampion{{AreaID: 1, BranchID: 2, PlayerID: 21, NickName: "fixture-one", ServerID: 1, Sex: 1}, {AreaID: 2, BranchID: 1, PlayerID: 22, NickName: "fixture-two", ServerID: 2, Sex: 0}}}}}
	_, err = st.Transaction(w, func() *storage.Role { return &storage.Role{Account: w, ID: 9000000000864} }, func(r *storage.Role) error {
		b, er := json.Marshal(p)
		r.Data = map[string]json.RawMessage{gameplay.BudoChampionsKey: b}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Transaction("reader", func() *storage.Role { return user.Initial("reader") }, func(r *storage.Role) error { r.ID = 11; r.Set(1061, 1); r.Set(gameplay.Key(2004, 5070), 1); return nil })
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
	for _, op := range []string{"finalRank", "getRoster"} {
		obj := map[string]any{"activityId": int64(864), "session": int64(4)}
		q := proto.Request{Sequence: 1, Module: "budo", Operation: op, Data: obj}
		out, err := reg.Dispatch(s, q)
		if err != nil || out.Response.Code != nil {
			t.Fatal(out, err)
		}
		if len(out.Response.Changed) > 0 || len(out.Pushes) > 0 {
			t.Fatal("query mutated state")
		}
		b, err := msgpack.Marshal(out.Response.Data)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err = msgpack.Unmarshal(b, &decoded); err != nil {
			t.Fatal(err)
		}
		fixture[op] = decoded
		obj["branchInfo"] = map[string]any{"areaId": 1}
		out, err = reg.Dispatch(s, q)
		if err != nil || out.Response.Code == nil {
			t.Fatal("extra selector", out, err)
		}
		delete(obj, "branchInfo")
		obj["session"] = int64(9007199254740992)
		out, err = reg.Dispatch(s, q)
		if err != nil || out.Response.Code == nil {
			t.Fatal("unsafe session", out, err)
		}
		obj["session"] = int64(4)
		s.RoleID = 12
		out, err = reg.Dispatch(s, q)
		if err != nil || out.Response.Code == nil {
			t.Fatal("wrong role", out, err)
		}
		s.RoleID = 11
		out, err = reg.Dispatch(s, q)
		if err != nil || out.Response.Code != nil {
			t.Fatal("refusal broke session", out, err)
		}
	}
	if path := os.Getenv("BUDO_CHAMPIONS_FIXTURE_OUT"); path != "" {
		b, _ := json.Marshal(fixture)
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
