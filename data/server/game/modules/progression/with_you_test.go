package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestWithYouRoutesAndPushes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerWithYouWorld(reg, "with-you-route-world")
	sessions := []*message.Session{}
	for _, name := range []string{"withyou-a", "withyou-b"} {
		r, er := store.Transaction(name, func() *storage.Role { return user.Initial(name) }, func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 5026), 1)
			return e.Grant(r, gameplay.NewAward(), 137002, 20)
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions = append(sessions, &message.Session{Authenticated: true, Account: name, RoleID: r.ID})
	}
	a, b := sessions[0], sessions[1]
	seq := int64(0)
	call := func(s *message.Session, op string, x map[string]any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "withYou", Operation: op, Data: x})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	for _, op := range []string{"firstEnter", "suggest", "search", "invite", "accept", "reject", "go", "claimSerendipity"} {
		if call(a, op, map[string]any{"activity": 838, "extra": 1}).Response.Code == nil {
			t.Fatal("extra accepted", op)
		}
	}
	for _, s := range sessions {
		out := call(s, "firstEnter", map[string]any{"activity": 838})
		if out.Response.Code != nil || len(out.Pushes) != 1 || out.Pushes[0].OpCode != 2050001 {
			t.Fatal("enter push", out)
		}
	}
	if out := call(a, "invite", map[string]any{"activity": 838, "invitee": b.RoleID}); out.Response.Code != nil {
		t.Fatal(out)
	}
	if len(ctx.Drain(b)) == 0 {
		t.Fatal("missing peer invite push")
	}
	if out := call(b, "accept", map[string]any{"activity": 838, "inviter": a.RoleID}); out.Response.Code != nil {
		t.Fatal(out)
	}
	args := map[string]any{"activity": 838, "ten": false}
	if out := call(a, "go", args); out.Response.Code != nil {
		t.Fatal(out)
	}
	seq--
	if out := call(a, "go", args); out.Response.Code != nil {
		t.Fatal("replay", out)
	}
	seq--
	if out := call(a, "go", map[string]any{"activity": 838, "ten": true}); out.Response.Code == nil {
		t.Fatal("fingerprint changed")
	}
	r, err := store.LoadOrCreate(a.Account, func() *storage.Role { return user.Initial(a.Account) })
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 137002)) != 19 {
		t.Fatal("duplicate debit", err)
	}
	if out := call(a, "suggest", map[string]any{"activity": 838, "size": 20, "singledog": false}); out.Response.Code != nil {
		t.Fatal("after refusal", out)
	}
}
