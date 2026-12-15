package progression

import (
	"encoding/json"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestEvergrandePersonalEntryWithoutAuctionMembership(t *testing.T) {
	f := newAstrologyFixture(t)
	ctx := &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerLocalEvergrandeAuction(reg, "personal-test-world", unionAccount)
	f.mutate(func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6000), 1); return nil })
	sequence := int64(100)
	frames := map[string]any{}
	call := func(op string, success bool) map[string]any {
		t.Helper()
		sequence++
		out, err := reg.Dispatch(f.s, proto.Request{Sequence: sequence, Module: "evergrande", Operation: op})
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s: %+v %v", op, out.Response, err)
		}
		if !success {
			return nil
		}
		return out.Response.Data.(map[string]any)
	}
	frames["personal"] = call("enter", true)
	call("getCurBidRoundInfo", false)
	call("activateBuff", true)
	call("welcome", true)
	frames["personalResume"] = call("enter", true)
	world, err := f.store.LoadOrCreate("personal-test-world", func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(world.Data["evergrande:local-auction:865"]) != 0 {
		t.Fatal("personal entry created auction roster")
	}
	// An established auction snapshot excludes this later guild member.
	other := user.Initial("existing-auction-leader")
	other.ID = 919191
	other.Set(gameplay.Key(2004, 6000), 1)
	if _, err = f.store.LoadOrCreate(other.Account, func() *storage.Role { return other }); err != nil {
		t.Fatal(err)
	}
	updateUnion := func(include bool) {
		t.Helper()
		_, er := f.store.Transaction(unionAccount, func() *storage.Role {
			return &storage.Role{ID: 999, Account: unionAccount, Attributes: map[string]any{}}
		}, func(r *storage.Role) error {
			u := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{55: {ID: 55, Members: map[int64]gameplay.UnionMember{other.ID: {ID: other.ID, Account: other.Account, Job: 1}}}}}
			if include {
				u.Guilds[55].Members[f.s.RoleID] = gameplay.UnionMember{ID: f.s.RoleID, Account: f.s.Account, Job: 4}
			}
			raw, er := json.Marshal(u)
			if r.Data == nil {
				r.Data = map[string]json.RawMessage{}
			}
			r.Data["unions"] = raw
			return er
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	updateUnion(false)
	out, err := reg.Dispatch(&message.Session{Authenticated: true, RoleID: other.ID, Account: other.Account}, proto.Request{Sequence: 1, Module: "evergrande", Operation: "getCurBidRoundInfo"})
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	out, err = reg.Dispatch(&message.Session{Authenticated: true, RoleID: other.ID, Account: other.Account}, proto.Request{Sequence: 2, Module: "evergrande", Operation: "enter"})
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	frames["enrolledGuild"] = out.Response.Data
	updateUnion(true)
	frames["lateGuild"] = call("enter", true)
	call("getCurBidRoundInfo", false)
	actor, err := f.store.LoadOrCreate(f.s.Account, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	coins := gameplay.Get(actor, gameplay.Key(13005, 156103))
	// Reopen the same file storage and replace the authenticated session.
	f.store.Close()
	reopened, err := storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	ctx.Store = reopened
	f.store = reopened
	old := f.s
	f.s = &message.Session{Authenticated: true, RoleID: old.RoleID, Account: old.Account}
	frames["relogin"] = call("enter", true)
	call("getCurBidRoundInfo", false)
	actor, err = reopened.LoadOrCreate(f.s.Account, func() *storage.Role { return nil })
	if err != nil || gameplay.Get(actor, gameplay.Key(13005, 156103)) != coins {
		t.Fatal("relogin reset coins", err)
	}
	for name, raw := range frames {
		entry := raw.(map[string]any)
		buff, ok := entry["buffInfo"].(map[string]any)
		if !ok {
			t.Fatal("missing buff", name)
		}
		day, _ := message.Integer(buff["buffActivateDay"])
		if name != "personal" && name != "enrolledGuild" && day != 1 {
			t.Fatal("buff lost", name, buff)
		}
	}
	if path := os.Getenv("EVERGRANDE_ENTRY_WIRE"); path != "" {
		raw, err := json.MarshalIndent(frames, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
