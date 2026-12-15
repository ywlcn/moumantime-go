package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestExplorationNativeRankingRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	ctx := &message.Context{Engine: e, Store: st, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	actor, err := st.Transaction("native-exploration-ranks", func() *storage.Role { return user.Initial("native-exploration-ranks") }, func(r *storage.Role) error {
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 5037), 1)
		r.Set(gameplay.Key(2004, 8030), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Authenticated: true, Account: actor.Account, RoleID: actor.ID}
	seq := int64(0)
	for _, q := range [][3]int64{{863, 1, 161}, {863, 2, 161}, {863, 406, 0}, {867, 2801, 0}, {867, 2802, 0}} {
		seq++
		out, err := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "rank", Operation: "list", Data: map[string]any{"activityId": q[0], "rankType": q[1], "bigRankType": q[2]}})
		if err != nil || out.Response.Code != nil {
			t.Fatal(q, err, out.Response.Code)
		}
		b, _ := json.Marshal(out.Response.Data)
		var result gameplay.ActivityRankListResult
		if err = json.Unmarshal(b, &result); err != nil {
			t.Fatal(err)
		}
		var rows struct{ RankInfo []any }
		if err = json.Unmarshal([]byte(result.RankMsg.RankList), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows.RankInfo) != 30 || result.RankMsg.MyRank != 0 {
			t.Fatal("unjoined native display", q, result)
		}
		seq++
		out, err = reg.Dispatch(session, proto.Request{Sequence: seq, Module: "activity", Operation: "getCommonRankReward", Data: map[string]any{"activityId": q[0], "rankType": q[1]}})
		if err != nil || out.Response.Code == nil {
			t.Fatal("NPC granted reward", q, err)
		}
	}
	seq++
	out, err := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "rank", Operation: "list", Data: map[string]any{"activityId": int64(863), "rankType": int64(1), "bigRankType": int64(277)}})
	if err != nil || out.Response.Code == nil {
		t.Fatal("foreign partition accepted", err)
	}
}
