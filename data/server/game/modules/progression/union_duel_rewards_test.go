package progression

import (
	"encoding/base64"
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestUnionDuelRewardsNativeRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	begin := int64(1792972800)
	now := begin + 60
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	account := "stage2-a-union-duel-route"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(1061, 1); r.Set(gameplay.Key(2004, 8009), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	ledger := gameplay.UnionDuelLedger{Begin: begin, End: begin + 172800, ShowEnd: begin + 259200, LockAt: begin - 900, Server: 1,
		Members: map[int64]gameplay.UnionDuelMember{r.ID: {Account: account, Union: 88, Enemy: 89}},
		Days:    []gameplay.UnionDuelDay{{Begin: begin, End: begin + 86400, Scores: map[int64]int64{r.ID: 7}, UnionScores: map[int64]int64{88: 30}}, {Begin: begin + 86400, End: begin + 172800, Scores: map[int64]int64{r.ID: 0}, UnionScores: map[int64]int64{88: 0}}},
		Boxes:   []gameplay.UnionDuelBox{{Day: 1, NeedPersonScore: 5, NeedGroupScore: 10, Rewards: []gameplay.UnionDuelReward{{Item: 101000, Count: 2}}}}}
	install := func() {
		t.Helper()
		_, er := st.Transaction("\x00system/union-duel/862/1", func() *storage.Role {
			return &storage.Role{ID: 9000000000862, Account: "\x00system/union-duel/862/1", Attributes: map[string]any{}}
		}, func(w *storage.Role) error {
			b, er := json.Marshal(ledger)
			if er != nil {
				return er
			}
			if w.Data == nil {
				w.Data = map[string]json.RawMessage{}
			}
			w.Data["union-duel:ledger:862"] = b
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	install()
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerUnionDuelRewards(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	events := []map[string]any{}
	call := func(op string, seq int64, refuse bool) {
		t.Helper()
		q := map[string]any{"activityId": int64(862)}
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "unionDuel", Operation: op, Data: q})
		if er != nil {
			t.Fatal(er)
		}
		if (out.Response.Code != nil) != refuse {
			t.Fatal(op, out.Response)
		}
		b, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		events = append(events, map[string]any{"operation": op, "response": base64.StdEncoding.EncodeToString(b), "refused": refuse})
	}
	call("enter", 1, false)
	// Missing ranker data is not silently presented as an unranked positive score.
	call("personTodayRank", 10, true)
	ledger.Days[0].PersonRanks = map[int64]int64{r.ID: 1}
	install()
	call("personTodayRank", 11, false)
	call("getGroupReward", 12, false)
	call("getGroupReward", 12, false)
	call("getGroupReward", 13, true)
	now = begin + 86401
	ledger.Days[0].Settled = true
	ledger.Days[0].Ranking = map[int64]gameplay.UnionDuelRanking{r.ID: {Rank: 1, Rewards: []gameplay.UnionDuelReward{{Item: 101000, Count: 9}}}}
	install()
	call("enter", 14, false)
	call("getLastRankingReward", 15, false)
	call("getLastRankingReward", 15, false)
	call("getLastRankingReward", 16, true)
	call("groupRank", 17, true)
	// This is a test-only authoritative pair; no production match is generated.
	ledger.Members[r.ID] = gameplay.UnionDuelMember{Account: account, Union: 88, Enemy: 89, Job: 1}
	ledger.Members[882025862002] = gameplay.UnionDuelMember{Account: "stage2-a-query-peer", Union: 89, Enemy: 88, Job: 1}
	install()
	standings := gameplay.UnionDuelStandings{Begin: begin, ActivityCount: 1, Groups: map[int64]gameplay.UnionDuelGroup{1: {
		Servers: []int64{1}, DayWinners: []int64{88, 0}, Leader: r.ID,
		Unions: map[int64]gameplay.UnionDuelStanding{88: {Name: "Union A", Flag: 1, Server: 1, Exp: 100, TotalScoreOfCompetition: 1, CurrentGoodManID: r.ID, ExcellentPlayerID: []int64{r.ID, 0}}, 89: {Name: "Union B", Flag: 1, Server: 1, Exp: 50, ExcellentPlayerID: []int64{882025862002, 0}}},
	}}}
	_, err = st.Transaction("\x00system/union-duel/862/1", nil, func(w *storage.Role) error {
		b, er := json.Marshal(standings)
		if er == nil {
			w.Data["union-duel:standings:862"] = b
		}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now = begin - 30
	call("applyRankDetail", 18, false)
	call("groupRank", 19, true)
	now = begin + 86401
	call("groupRank", 20, false)
	if p := os.Getenv("UNION_DUEL_WIRE_OUT"); p != "" {
		b, er := json.Marshal(events)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
