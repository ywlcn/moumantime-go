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

func TestMonsterIndexedRegistryClaimReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	account := "monster-indexed-claim"
	actor, err := s.LoadOrCreate(account, func() *storage.Role {
		r := user.Initial(account)
		r.Set(gameplay.Key(2004, 2001), 1)
		r.Set(2077, (now.Unix()+28800)/86400)
		r.Set(3077, 100)
		return r
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).registerMonster(reg)
	session := &message.Session{Account: account, RoleID: actor.ID, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "monster", Operation: "gainRankAward"}
	out, err := reg.Dispatch(session, q)
	if err != nil || out.Response.Code != nil {
		t.Fatalf("claim %+v %v", out.Response, err)
	}
	if award, ok := out.Response.Data.(*gameplay.Award); !ok || len(award.IDs) == 0 {
		t.Fatalf("award=%v", out.Response.Data)
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	roles, err := s.RolesByAccount([]string{account})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(roles[account], 4077) != (now.Unix()+28800)/86400+1 {
		t.Fatal("claim flag not persisted")
	}
	reg = message.NewRegistry()
	(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).registerMonster(reg)
	out, err = reg.Dispatch(&message.Session{Account: account, RoleID: actor.ID, Authenticated: true}, q)
	if err != nil || out.Response.Code == nil {
		t.Fatalf("duplicate %+v %v", out.Response, err)
	}
}
