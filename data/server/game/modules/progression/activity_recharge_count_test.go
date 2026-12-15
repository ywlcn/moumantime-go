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

func TestActivityRechargeCountRegistryClaimFresh(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ids := map[string]int64{}
	for _, a := range []string{"claim-actor", "claim-peer"} {
		r, err := s.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 5019), 1)
			r.Set(1052, 8)
			r.Set(2052, "test union")
			return e.GenericActivityObserve(r)
		})
		if err != nil {
			t.Fatal(err)
		}
		ids[a] = r.ID
	}
	if _, err = s.DisplayRankingRoles(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Transaction("claim-peer", func() *storage.Role { return nil }, func(r *storage.Role) error { return e.RecordActivityRecharge(r, 802, "verified-test-receipt", 10) }); err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).registerActivities(reg)
	session := &message.Session{Account: "claim-actor", RoleID: ids["claim-actor"], Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "activity", Operation: "getConditionRewards", Data: map[string]any{"activityId": int64(802), "idList": []any{int64(2)}}}
	result, err := reg.Dispatch(session, q)
	if err != nil || result.Response.Code != nil {
		t.Fatalf("claim failed %+v %v", result.Response, err)
	}
	s.Close()
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	reg = message.NewRegistry()
	(&Module{Context: &message.Context{Store: reopened, Engine: e, Initialize: user.Initial}}).registerActivities(reg)
	result, err = reg.Dispatch(session, q)
	if err != nil || result.Response.Code == nil {
		t.Fatalf("duplicate claim accepted %+v %v", result.Response, err)
	}
}
