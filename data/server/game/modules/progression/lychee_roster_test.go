package progression

import (
	"encoding/json"
	"fmt"

	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestLycheeRosterConcurrentActualGuildsAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("lychee-base-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	actor, err := a.Transaction(account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6140), true); r.Set(1052, 7654321); return nil })
	if err != nil {
		t.Fatal(err)
	}
	// Isolated ledger names preserve production fixture independence even when a
	// real DB is selected by the parent. Both real stores share this exact world.
	worldAccount := fmt.Sprintf("\x00test/lychee/%d", time.Now().UnixNano())
	unionWorld := worldAccount + "/union"
	unionInit := func() *storage.Role {
		return &storage.Role{ID: 9000000000765, Account: unionWorld, Attributes: map[string]any{}}
	}
	_, err = a.Transaction(unionWorld, unionInit, func(r *storage.Role) error {
		registry := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{7654321: {ID: 7654321, Leader: actor.ID, Created: now.Add(-40 * 24 * time.Hour).Unix(), Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: account, Job: 1, Joined: now.Add(-40 * 24 * time.Hour).Unix()}}}}}
		raw, er := json.Marshal(registry)
		if er != nil {
			return er
		}
		r.Data = map[string]json.RawMessage{"unions": raw}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	regFor := func(store *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
		m.registerLycheeRosterWorld(reg, worldAccount, unionWorld, unionInit)
		return reg
	}
	ra, rb := regFor(a), regFor(b)
	session := &message.Session{Account: account, RoleID: actor.ID, Authenticated: true}
	call := func(reg *message.Registry, op string, data any) message.Result {
		out, er := reg.Dispatch(session, proto.Request{Sequence: 101, Module: "lychee", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := ra
			if i%2 == 1 {
				r = rb
			}
			out := call(r, "getUnionList", nil)
			if out.Response.Code != nil {
				t.Error(out.Response)
			}
			out = call(r, "getMemberList", map[string]any{"unionId": int64(7654321)})
			if out.Response.Code != nil {
				t.Error(out.Response)
			}
		}(i)
	}
	wg.Wait()
	out := call(rb, "getUnionList", nil)
	list := out.Response.Data.(map[string]any)["unionList"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["unionId"] != int64(7654321) {
		t.Fatal("fake unions", list)
	}
	members := call(rb, "getMemberList", map[string]any{"unionId": int64(7654321)})
	ml := members.Response.Data.(map[string]any)["joinMemberInfoList"].([]any)
	if len(ml) != 1 || ml[0].(map[string]any)["roleId"] != actor.ID {
		t.Fatal("fake members", ml)
	}
	if out := call(rb, "getMemberList", map[string]any{"unionId": int64(999)}); out.Response.Code == nil {
		t.Fatal("unknown guild accepted")
	}
	if out := call(rb, "getUnionList", map[string]any{"unionId": int64(7654321)}); out.Response.Code == nil {
		t.Fatal("extra fields accepted")
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_ROSTER_FIXTURE"); p != "" {
		raw, err := json.MarshalIndent(map[string]any{"unions": out.Response.Data, "members": members.Response.Data}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		a.Close()
	}
	c := open()
	defer c.Close()
	out = call(regFor(c), "getMemberList", map[string]any{"unionId": int64(7654321)})
	if out.Response.Code != nil || len(out.Response.Data.(map[string]any)["joinMemberInfoList"].([]any)) != 1 {
		t.Fatal("reopen failed", out.Response)
	}
	// Persist a late leave/rejoin after the original signup; stale season ledger
	// membership must not confer qualification or appear in the locked roster.
	_, err = c.Transaction(unionWorld, unionInit, func(r *storage.Role) error {
		g, er := gameplay.ReadUnions(r)
		if er != nil {
			return er
		}
		member := g.Guilds[7654321].Members[actor.ID]
		member.Joined = now.Add(10 * 24 * time.Hour).Unix()
		g.Guilds[7654321].Members[actor.ID] = member
		raw, er := json.Marshal(g)
		if er != nil {
			return er
		}
		r.Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out = call(regFor(c), "getMemberList", map[string]any{"unionId": int64(7654321)})
	if out.Response.Code != nil || len(out.Response.Data.(map[string]any)["joinMemberInfoList"].([]any)) != 0 {
		t.Fatal("persisted late rejoin admitted", out.Response)
	}

}
