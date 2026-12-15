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

func TestBudoFightDetailRoutePersistenceAndConsumerWire(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	world := "\x00system/budo/864/1"
	p := gameplay.BudoFightArchive{Server: 1, Readers: map[int64]string{11: "budo-reader"}, Matches: []gameplay.BudoArchivedMatch{{Area: 1, Branch: 2, Round: 3, Session: 4, CompletedAt: 950, Detail: gameplay.BudoFightDetail{LeftRole: 21, RightRole: 22, WinRole: 21, ReportList: []gameplay.BudoFightReport{{BeginTime: 800, OverTime: 850, WinRoleID: 22, ReplayID: "fixture-first"}, {BeginTime: 900, OverTime: 950, WinRoleID: 21, ReplayID: "fixture-second"}}}}}}
	_, err = store.Transaction(world, func() *storage.Role { return &storage.Role{Account: world, ID: 9000000000864} }, func(r *storage.Role) error {
		raw, er := json.Marshal(p)
		r.Data = map[string]json.RawMessage{gameplay.BudoFightArchiveKey: raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Transaction("budo-reader", func() *storage.Role { return user.Initial("budo-reader") }, func(r *storage.Role) error { r.ID = 11; r.Set(1061, 1); r.Set(gameplay.Key(2004, 5070), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Now: func() time.Time { return time.Unix(1000, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	s := &message.Session{Account: "budo-reader", RoleID: 11, Authenticated: true}
	obj := map[string]any{"activityId": int64(864), "round": int64(3), "session": int64(4), "branchInfo": map[string]any{"areaId": int64(1), "branchId": int64(2)}}
	q := proto.Request{Sequence: 1, Module: "budo", Operation: "fightDetail", Data: obj}
	out, err := reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	if len(out.Response.Changed) != 0 || len(out.Pushes) != 0 {
		t.Fatal("query produced mutations")
	}
	wire, err := msgpack.Marshal(out.Response.Data)
	if err != nil {
		t.Fatal(err)
	}
	var decoded gameplay.BudoFightDetail
	if err = msgpack.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.WinRole != 21 || len(decoded.ReportList) != 2 {
		t.Fatal(decoded)
	}
	if path := os.Getenv("BUDO_FIGHT_FIXTURE_OUT"); path != "" {
		raw, _ := json.Marshal(decoded)
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	obj["account"] = "other"
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("extra field accepted")
	}
	delete(obj, "account")
	obj["branchInfo"].(map[string]any)["roleId"] = 99
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("extra branch selector accepted")
	}
	delete(obj["branchInfo"].(map[string]any), "roleId")
	s.RoleID = 12
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("wrong identity accepted")
	}
	s.RoleID = 11
	obj["round"] = int64(9007199254740992)
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("unsafe integer accepted")
	}
	obj["round"] = int64(3)
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal("refusal broke session")
	}
}
