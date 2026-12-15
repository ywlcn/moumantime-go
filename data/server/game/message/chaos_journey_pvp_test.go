package message

import (
	"encoding/json"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestChaosJourneyPVPDrainWindowScope(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Now: func() time.Time { return now }}
	base := &storage.Role{ID: 22, Account: "chaos-window", Attributes: map[string]any{"1061": int64(1)}}
	period := e.ChaosJourneyMain(base).(map[string]any)["beginShowTime"].(int64) / 1000
	initial := func(account string) *storage.Role {
		r := &storage.Role{ID: 22, Account: account, Attributes: map[string]any{"1061": int64(1)}, Data: map[string]json.RawMessage{}}
		raw, _ := json.Marshal(gameplay.ChaosJourneyExploreState{Period: period, Entered: true, Region: 1, Life: 1})
		r.Data["chaos-journey:explore:v1"] = raw
		return r
	}
	if _, err = s.LoadOrCreate(base.Account, func() *storage.Role { return initial(base.Account) }); err != nil {
		t.Fatal(err)
	}
	c := &Context{Store: s, Engine: e, Initialize: initial}
	p := &gameplay.ChaosJourneyPVPPush{Engine: e, World: "chaos-world", Period: period, Server: 1, Group: 0, Region: 1, Recipient: 22, Kind: 2700071, Data: map[string]any{"attackerPlayerId": int64(22), "targetPlayerId": int64(33), "regionId": int64(1), "winnerKillStreak": int64(1), "victimKillStreak": int64(0)}}
	a := &Session{Account: base.Account, RoleID: 22, Authenticated: true, ChaosExploreActivity: 818}
	b := &Session{Account: base.Account, RoleID: 22, Authenticated: true, ChaosExploreActivity: 818}
	closed := &Session{Account: base.Account, RoleID: 22, Authenticated: true}
	enqueue := func() { c.Enqueue(base.Account, proto.Push{Sequence: -3, OpCode: 2700071, Data: p}) }
	enqueue()
	for _, session := range []*Session{a, b} {
		out := c.Drain(session)
		if len(out) != 1 || out[0].OpCode != 2700071 {
			t.Fatal("visible window lost notice", out)
		}
		if len(c.Drain(session)) != 0 {
			t.Fatal("duplicate notice")
		}
	}
	if len(c.Drain(closed)) != 0 {
		t.Fatal("non-explore window received marquee")
	}
	enqueue()
	_, err = s.TransactionMany(map[string]func() *storage.Role{base.Account: func() *storage.Role { return initial(base.Account) }}, func(rs map[string]*storage.Role) error { rs[base.Account].Set(1061, 2); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Drain(a)) != 0 {
		t.Fatal("cross-server queued notice")
	}
	enqueue()
	b.RoleID = 23
	if len(c.Drain(b)) != 0 {
		t.Fatal("replaced role received notice")
	}
}
