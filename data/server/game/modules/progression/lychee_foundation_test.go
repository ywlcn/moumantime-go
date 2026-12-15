package progression

import (
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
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

func TestLycheeFoundationConcurrentRealGuildBootstrapAndReopen(t *testing.T) {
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
	regFor := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerLycheeFoundationWorld(reg, worldAccount, unionWorld, unionInit)
		return reg
	}
	ra, rb := regFor(a), regFor(b)
	session := &message.Session{Account: account, RoleID: actor.ID, Authenticated: true}
	call := func(reg *message.Registry) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 101, Module: "lychee", Operation: "getBaseData"})
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg)
			if er != nil || out.Response.Code != nil {
				t.Error(out.Response.Code, er)
			} else if data := out.Response.Data.(gameplay.LycheeBase); !data.HasQualification || data.UnionID != 7654321 || data.GroupIndex != 1 || len(data.StageTimeList) != 4 {
				t.Error(data)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	out, err := call(ra)
	if err != nil || out.Response.Code != nil {
		t.Fatal(out.Response.Code, err)
	}
	shared, err := b.LoadOrCreate(worldAccount, func() *storage.Role { r := lycheeWorldInitial(); r.Account = worldAccount; return r })
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := gameplay.ReadLycheeWorld(shared)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Servers[gameplay.Get(actor, 1061)].Entrants) != 1 {
		t.Fatal("query fabricated guilds")
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_BASE_WIRE"); p != "" {
		wire, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"base": wire, "nowSec": now.Unix()}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		a.Close()
		c := open()
		defer c.Close()
		shared, er := c.LoadOrCreate(worldAccount, func() *storage.Role { r := lycheeWorldInitial(); r.Account = worldAccount; return r })
		if er != nil {
			t.Fatal(er)
		}
		ledger, er := gameplay.ReadLycheeWorld(shared)
		if er != nil || len(ledger.Servers[gameplay.Get(actor, 1061)].Entrants) != 1 {
			t.Fatal("lychee reopen", er)
		}
	}
}
