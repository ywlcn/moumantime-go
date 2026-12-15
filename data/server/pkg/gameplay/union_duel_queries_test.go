package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionDuelQueriesFrozenScopeAndTiming(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	begin := int64(1792972800)
	now := begin - 901
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	actor := &storage.Role{ID: 882025862001, Account: "stage2-a-query", Attributes: map[string]any{}}
	actor.Set(1061, 1)
	actor.Set(Key(2004, 8009), 1)
	world := &storage.Role{}
	ledger := UnionDuelLedger{Begin: begin, End: begin + 86400, ShowEnd: begin + 172800, LockAt: begin - 900, Server: 1, Members: map[int64]UnionDuelMember{actor.ID: {Account: actor.Account, Union: 88, Enemy: 89, Job: 1}, 882025862002: {Account: "stage2-a-peer", Union: 89, Enemy: 88, Job: 2}, 882025862003: {Account: "stage2-a-private", Union: 90, Enemy: 91, Job: 1}}, Days: []UnionDuelDay{{Begin: begin, End: begin + 86400, Scores: map[int64]int64{actor.ID: 7}, UnionScores: map[int64]int64{88: 7, 89: 5}}}}
	own := UnionDuelStanding{Name: "A", Flag: 1, Server: 1, ExcellentPlayerID: []int64{0}}
	other := UnionDuelStanding{Name: "B", Flag: 1, Server: 1, ExcellentPlayerID: []int64{0}}
	group := UnionDuelGroup{Servers: []int64{1}, Unions: map[int64]UnionDuelStanding{88: own, 89: other}, DayWinners: []int64{0}}
	p := UnionDuelStandings{Begin: begin, ActivityCount: 2, Groups: map[int64]UnionDuelGroup{1: group, 2: {Servers: []int64{1}, Unions: map[int64]UnionDuelStanding{90: {Name: "Private", Flag: 1, Server: 1}}}}}
	save := func() {
		t.Helper()
		if er := writePrivate(world, unionDuelLedgerKey, ledger); er != nil {
			t.Fatal(er)
		}
		if er := writePrivate(world, unionDuelQueryKey, p); er != nil {
			t.Fatal(er)
		}
	}
	save()
	query := func(op string) (any, error) { return e.UnionDuelRewards(world, actor, op, 862) }
	if _, er := query("applyRankDetail"); !IsRefusal(er) {
		t.Fatal("prelock access", er)
	}
	now = begin - 900
	v, err := query("applyRankDetail")
	if err != nil {
		t.Fatal(err)
	}
	g := v.(map[string]any)
	if len(g["unionInfoList"].([]any)) != 2 || len(g["joinMemberList"].([]any)) != 2 {
		t.Fatal("other group leaked", v)
	}
	if _, er := query("groupRank"); !IsRefusal(er) {
		t.Fatal("preplay standings", er)
	}
	now = begin + 60
	v, err = query("groupRank")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.(map[string]any)["unionId2Info"].(map[string]any)) != 2 {
		t.Fatal(v)
	}
	group.Winner = 88
	p.Groups[1] = group
	save()
	if _, er := query("groupRank"); !IsRefusal(er) {
		t.Fatal("early final result", er)
	}
	group.Winner = 0
	group.DayWinners = []int64{88}
	p.Groups[1] = group
	save()
	if _, er := query("groupRank"); !IsRefusal(er) {
		t.Fatal("unsettled day winner", er)
	}
	group.DayWinners = []int64{0}
	own.CurrentGoodManID = 882025862003
	group.Unions[88] = own
	p.Groups[1] = group
	save()
	if _, er := query("groupRank"); !IsRefusal(er) {
		t.Fatal("foreign group hero", er)
	}
	own.CurrentGoodManID = 0
	group.Unions[88] = own
	p.Groups[1] = group
	p.Groups[3] = group
	save()
	if _, er := query("applyRankDetail"); !IsRefusal(er) {
		t.Fatal("ambiguous group", er)
	}
	delete(p.Groups, 3)
	now = ledger.End + 1
	save()
	if _, er := query("groupRank"); !IsRefusal(er) {
		t.Fatal("missing final result", er)
	}
	group.Winner = 88
	p.Groups[1] = group
	save()
	if _, er := query("groupRank"); !IsRefusal(er) {
		t.Fatal("missing daily result", er)
	}
	group.DayWinners = []int64{88}
	own.TotalScoreOfCompetition = 1
	own.ExcellentPlayerID = []int64{actor.ID}
	group.Unions[88] = own
	p.Groups[1] = group
	ledger.Days[0].Settled = true
	save()
	if _, er := query("groupRank"); er != nil {
		t.Fatal("authoritative settled result", er)
	}
}
