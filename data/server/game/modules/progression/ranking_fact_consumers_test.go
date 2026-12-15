package progression

import (
	"encoding/json"
	"fmt"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestAgeRankRequestFreezesOtherReachedAges(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	ages := e.AgeRankingIDs()
	if len(ages) < 2 {
		t.Fatal("need two ranked ages")
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	actor, err := s.LoadOrCreate("age-facts-actor", func() *storage.Role {
		r := user.Initial("age-facts-actor")
		r.Set(1061, 77)
		for _, id := range ages[:2] {
			r.Set(gameplay.Key(2007, id), true)
			r.Set(gameplay.Key(6007, id), e.Sec()-10)
		}
		return r
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).registerAgeRanks(reg)
	out, err := reg.Dispatch(&message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "leader", Operation: "getAgeRankList", Data: map[string]any{"tid": ages[0]}})
	if err != nil || out.Response.Code != nil {
		t.Fatalf("rank %+v %v", out.Response, err)
	}
	world, err := s.LoadOrCreate(ageRankAccount, func() *storage.Role { t.Fatal("age ledger not created"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	var ledger gameplay.AgeRankLedger
	if err = json.Unmarshal(world.Data["age:ranks"], &ledger); err != nil {
		t.Fatal(err)
	}
	for _, id := range ages[:2] {
		list := ledger.Lists[fmt.Sprintf("77:%d", id)]
		if len(list) != 1 || list[0].RoleID != actor.ID {
			t.Fatalf("age %d not frozen: %v", id, list)
		}
	}
}

func TestRankSummaryPeriodBoundariesAndArchiveReopen(t *testing.T) {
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
	_, lo, hi := e.RankSummaryScope()
	periods := []int64{lo, hi, lo - 1, hi + 1, hi}
	var actor *storage.Role
	for i, p := range periods {
		account := fmt.Sprintf("summary-facts-%d", i)
		r, err := s.LoadOrCreate(account, func() *storage.Role {
			r := user.Initial(account)
			r.Set(1061, 77)
			if i == 4 {
				r.Set(1061, 78)
			}
			r.Data = map[string]json.RawMessage{}
			r.Data["activity:802"], _ = json.Marshal(gameplay.ActivityProgress{Period: p, Joined: true, Score: int64(100 + i)})
			return r
		})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			actor = r
		}
	}
	call := func(s *storage.Store) *gameplay.RankSummaryResult {
		t.Helper()
		reg := message.NewRegistry()
		(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).registerRankSummary(reg)
		out, err := reg.Dispatch(&message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "rankSummary", Operation: "getSummary"})
		if err != nil || out.Response.Code != nil {
			t.Fatalf("summary %+v %v", out.Response, err)
		}
		return out.Response.Data.(*gameplay.RankSummaryResult)
	}
	got := call(s)
	if len(got.SummaryInfoList) != 2 {
		t.Fatalf("period bounds: %+v", got)
	}
	for i, p := range []int64{lo, hi} {
		if got.SummaryInfoList[i].ActivityEndTime != (p+6*86400)*1000 {
			t.Fatalf("wrong period: %+v", got)
		}
	}
	_, err = s.Transaction(actor.Account, func() *storage.Role { return nil }, func(r *storage.Role) error {
		r.Data["activity:802"], _ = json.Marshal(gameplay.ActivityProgress{Period: lo, Joined: true, Score: 999})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	reopened := call(s)
	if len(reopened.SummaryInfoList) != 2 || reopened.SummaryInfoList[0].Score != 100 {
		t.Fatalf("archive rewritten: %+v", reopened)
	}
}
