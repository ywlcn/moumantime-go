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

func TestFourSeaTeamRoutesNotificationsAndReceipts(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := int64(1792400000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerFourSeaTeamsWorld(reg, "fourSea-route-world")
	sessions := []*message.Session{}
	for i, account := range []string{"fourSea-route-leader", "fourSea-route-member"} {
		r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = int64(86601 + i)
			r.Set(gameplay.Key(2004, 2066), 1)
			r.Set(1061, 1)
			return e.Sync(r)
		})
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	call := func(s *message.Session, seq int64, op string, args map[string]any) message.Result {
		if args == nil {
			args = map[string]any{}
		}
		args["activityId"] = 866
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fourSea", Operation: op, Data: args})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	create := map[string]any{"teamName": "真实船队", "firstCreateFlg": true}
	if call(sessions[0], 1, "teamCreate", create).Response.Code == nil {
		t.Fatal("unbound team created")
	}
	rules := gameplay.FourSeaTeamRules{Begin: e.Sec() - 100, TeamEnd: e.Sec() + 1000, End: e.Sec() + 2000, NameLimit: 12, CreateItem: 101000, CreateCount: 6, ApplyLimit: 10, UserApplyLimit: 3, JoinCD: 10, PageSize: 10, Servers: map[int64]bool{1: true}}
	_, err = st.Transaction("fourSea-route-world", func() *storage.Role {
		return &storage.Role{ID: 900866, Account: "fourSea-route-world", Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		b, _ := json.Marshal(rules)
		r.Data = map[string]json.RawMessage{"fourSea:team-rules:866": b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	made := call(sessions[0], 2, "teamCreate", create)
	if made.Response.Code != nil {
		t.Fatal(made)
	}
	tid := made.Response.Data.(map[string]any)["teamInfo"].(map[string]any)["teamId"].(int64)
	if call(sessions[0], 2, "teamCreate", create).Response.Code != nil {
		t.Fatal("replay refused")
	}
	leader, err := st.LoadOrCreate(sessions[0].Account, func() *storage.Role { return user.Initial(sessions[0].Account) })
	if err != nil || gameplay.Get(leader, 15125) != tid || gameplay.Get(leader, 12125) != 1 {
		t.Fatal("clone lost actor team projection", err)
	}
	if call(sessions[1], 1, "joinTeam", map[string]any{"teamId": tid}).Response.Code != nil {
		t.Fatal("apply failed")
	}
	notices := ctx.Drain(sessions[0])
	found := false
	for _, n := range notices {
		if n.OpCode == 1350035 {
			found = true
			data := n.Data.(map[string]any)["userData"].(map[string]any)
			if gameconfig.Row(data).N("applyTime") != now*1000 {
				t.Fatalf("native application time missing from drained notification: %#v", data)
			}
		}
	}
	if !found {
		t.Fatal("missing native leader notification")
	}
	approve := map[string]any{"playerId": sessions[1].RoleID}
	if call(sessions[0], 3, "teamApplyAgree", approve).Response.Code != nil {
		t.Fatal("approve failed")
	}
	notices = ctx.Drain(sessions[1])
	found = false
	for _, n := range notices {
		if n.OpCode == 1350036 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing native member notification")
	}
	if call(sessions[0], 3, "teamApplyAgree", approve).Response.Code != nil {
		t.Fatal("approve replay failed")
	}
	for _, n := range ctx.Drain(sessions[1]) {
		if n.OpCode == 1350036 {
			t.Fatal("repeated join push")
		}
	}
	member, err := st.LoadOrCreate(sessions[1].Account, func() *storage.Role { return user.Initial(sessions[1].Account) })
	if err != nil || gameplay.Get(member, 15125) != tid {
		t.Fatal("peer projection absent", err)
	}
	if call(sessions[1], 2, "teamInfo", map[string]any{"teamId": tid}).Response.Code != nil {
		t.Fatal("member view failed")
	}
	if call(sessions[1], 3, "teamCreate", map[string]any{"teamName": "wrong", "firstCreateFlg": 1}).Response.Code == nil {
		t.Fatal("nonboolean flag accepted")
	}
	if call(sessions[0], 4, "kickOutTeam", map[string]any{"playerId": sessions[1].RoleID}).Response.Code != nil {
		t.Fatal("kick failed")
	}
	now += 11
	if call(sessions[1], 4, "joinTeam", map[string]any{"teamId": tid}).Response.Code != nil {
		t.Fatal("reapply failed")
	}
	if call(sessions[0], 5, "teamApplyAgree", approve).Response.Code != nil {
		t.Fatal("reapprove failed")
	}
	for _, push := range ctx.Drain(sessions[1]) {
		if push.OpCode == 1350036 {
			data, ok := push.Data.(map[string]any)
			if !ok || gameconfig.Row(data).N("type") != 3 || gameconfig.Row(data["teamInfo"].(map[string]any)).N("teamId") != tid {
				t.Fatal("stale kick cleared rejoined team", push)
			}
		}
	}
	// An application queued before cancellation must not reappear at delivery.
	if call(sessions[1], 5, "quitTeam", nil).Response.Code != nil {
		t.Fatal("quit failed")
	}
	now += 11
	if call(sessions[1], 6, "joinTeam", map[string]any{"teamId": tid}).Response.Code != nil {
		t.Fatal("apply before cancel failed")
	}
	if call(sessions[1], 7, "teamApplyCancel", map[string]any{"teamId": tid}).Response.Code != nil {
		t.Fatal("cancel failed")
	}
	for _, push := range ctx.Drain(sessions[0]) {
		if push.OpCode == 1350035 {
			data, ok := push.Data.(map[string]any)
			if !ok || gameconfig.Row(data).N("type") == 1 {
				t.Fatal("stale application revived", push)
			}
		}
	}
	// A queued application is not an authority to notify after its schedule or
	// receiver eligibility changes, even when no request has reset the old world.
	for i, mode := range []string{"ended", "rebound", "unbound", "server", "locked"} {
		t.Run("queued-"+mode, func(t *testing.T) {
			seq := int64(8 + i*2)
			if call(sessions[1], seq, "joinTeam", map[string]any{"teamId": tid}).Response.Code != nil {
				t.Fatal("application before delivery failed")
			}
			bound, savedNow := rules, now
			switch mode {
			case "ended":
				now = rules.End
			case "rebound":
				bound.Begin++
			case "unbound":
				bound = gameplay.FourSeaTeamRules{}
			}
			writeRules := func(rules gameplay.FourSeaTeamRules) {
				_, err := st.Transaction("fourSea-route-world", nil, func(r *storage.Role) error {
					b, _ := json.Marshal(rules)
					r.Data["fourSea:team-rules:866"] = b
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			writeRole := func(server, unlocked int64) {
				_, err := st.Transaction(sessions[0].Account, nil, func(r *storage.Role) error {
					r.Set(1061, server)
					r.Set(gameplay.Key(2004, 2066), unlocked)
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			writeRules(bound)
			if mode == "server" {
				writeRole(99, 1)
			}
			if mode == "locked" {
				writeRole(1, 0)
			}
			for _, push := range ctx.Drain(sessions[0]) {
				if push.OpCode == 1350035 || push.OpCode == 1350036 {
					t.Fatal("obsolete team notice delivered", push.OpCode)
				}
			}
			now = savedNow
			writeRules(rules)
			writeRole(1, 1)
			if call(sessions[1], seq+1, "teamApplyCancel", map[string]any{"teamId": tid}).Response.Code != nil {
				t.Fatal("application changed by discarded notice")
			}
			ctx.Drain(sessions[0])
		})
	}
}
