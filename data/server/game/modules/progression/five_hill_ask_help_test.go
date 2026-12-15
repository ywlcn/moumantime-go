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

func TestFiveHillAskHelpRouteReceiptAndNativePush(t *testing.T) {
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := int64(1000)
	e := &gameplay.Engine{Now: func() time.Time { return time.Unix(now, 0) }}
	world := "\x00system/five-hill/863/1"
	p := gameplay.FiveHillSocial{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, Members: map[int64]gameplay.FiveHillSocialMember{11: {Account: "one", Team: 1}, 12: {Account: "two", Team: 1}}, Teams: map[int64][]int64{1: {11, 12}}, Traps: map[int64]gameplay.FiveHillTrap{11: {Begin: 900, Info: gameplay.FiveHillFogInfo{PlayerID: 11, EndTime: 1100}}}}
	_, err = st.Transaction(world, func() *storage.Role { return &storage.Role{ID: 9000000000863, Account: world} }, func(w *storage.Role) error {
		raw, x := json.Marshal(p)
		w.Data = map[string]json.RawMessage{gameplay.FiveHillSocialKey: raw}
		return x
	})
	if err != nil {
		t.Fatal(err)
	}
	for account, id := range map[string]int64{"one": 11, "two": 12} {
		_, err = st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.ID = id; r.Set(1061, 1); r.Set(gameplay.Key(2004, 5037), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	c := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: c}).RegisterHandlers(reg)
	s := &message.Session{Account: "one", RoleID: 11, Authenticated: true}
	peer := &message.Session{Account: "two", RoleID: 12, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "fiveHill", Operation: "doAction", Data: map[string]any{"activityId": int64(863), "actionList": []any{int64(2)}}}
	out, err := reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	// Require the real Context.Drain hook: private queue markers must never
	// escape to the transport, even when all fields are tagged as private.
	pushes := c.Drain(peer)
	if len(pushes) != 1 || pushes[0].OpCode != 50370104 {
		t.Fatal("missing peer notice", pushes)
	}
	native, ok := pushes[0].Data.(gameplay.FiveHillFogInfo)
	if !ok {
		t.Fatalf("Drain did not resolve private marker: %T", pushes[0].Data)
	}
	wire, _ := msgpack.Marshal(native)
	var decoded gameplay.FiveHillFogInfo
	if err = msgpack.Unmarshal(wire, &decoded); err != nil || decoded.PlayerID != 11 {
		t.Fatal(decoded, err)
	}
	if path := os.Getenv("FIVE_HILL_HELP_FIXTURE_OUT"); path != "" {
		raw, _ := json.Marshal(map[string]any{"response": out.Response.Data, "push": decoded})
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil || len(c.Drain(peer)) != 0 {
		t.Fatal("same sequence replayed notice", err)
	}
	q.Sequence = 2
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("duplicate help accepted")
	}
	q.Sequence = 3
	q.Data.(map[string]any)["actionList"] = []any{int64(1)}
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("unsupported escape action succeeded")
	}
	q.Sequence = 4
	q.Data.(map[string]any)["actionList"] = []any{int64(2)}
	out, err = reg.Dispatch(peer, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("nontrapped peer created trap")
	}
	marker := func(begin, trapBegin int64) *gameplay.FiveHillHelpPush {
		return &gameplay.FiveHillHelpPush{World: world, Begin: begin, Team: 1, Target: 11, End: 1100, TrapBegin: trapBegin}
	}
	for label, n := range map[string]*gameplay.FiveHillHelpPush{"prior period": marker(799, 900), "replacement trap": marker(800, 899)} {
		c.Enqueue("two", proto.Push{OpCode: 50370104, Data: n})
		if got := c.Drain(peer); len(got) != 0 {
			t.Fatal(label, "survived actual Drain", got)
		}
	}
	now = 1100
	c.Enqueue("two", proto.Push{OpCode: 50370104, Data: marker(800, 900)})
	if got := c.Drain(peer); len(got) != 0 {
		t.Fatal("expired notice survived Drain", got)
	}
	now = 1000
	_, err = st.Transaction(world, func() *storage.Role { return nil }, func(w *storage.Role) error {
		var state gameplay.FiveHillSocial
		if er := json.Unmarshal(w.Data[gameplay.FiveHillSocialKey], &state); er != nil {
			return er
		}
		delete(state.Traps, 11)
		raw, er := json.Marshal(state)
		w.Data[gameplay.FiveHillSocialKey] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	c.Enqueue("two", proto.Push{OpCode: 50370104, Data: marker(800, 900)})
	if got := c.Drain(peer); len(got) != 0 {
		t.Fatal("resolved trap survived actual Drain", got)
	}
}
