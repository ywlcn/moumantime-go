package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestTeamWestLandLogsRoute(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	c := &message.Context{Store: store, Engine: &gameplay.Engine{Now: func() time.Time { return time.Unix(1792400000, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: c}).RegisterHandlers(reg)
	_, err = store.Transaction("west-log-reader", func() *storage.Role { return user.Initial("west-log-reader") }, func(r *storage.Role) error {
		r.ID = 11
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 8030), 1)
		r.Data = map[string]json.RawMessage{}
		b, _ := json.Marshal(gameplay.TeamWestLandLogs{Account: r.Account, RoleID: 11, Begin: 1792399900, Logs: []gameplay.TeamWestLandLog{{LogType: 5, UserID: 11, ChapterID: 1, EventID: 51}}})
		r.Data[gameplay.TeamWestLandLogsKey] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &message.Session{Account: "west-log-reader", RoleID: 11, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "teamWestLand", Operation: "logList", Data: map[string]any{"activityId": int64(867), "limit": int64(100)}}
	out, err := reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("missing binding", out, err)
	}
	_, err = store.Transaction("\x00system/team-west-land/867/1", func() *storage.Role {
		return &storage.Role{ID: 9000000000867, Account: "\x00system/team-west-land/867/1"}
	}, func(r *storage.Role) error {
		r.Data = map[string]json.RawMessage{}
		b, _ := json.Marshal(gameplay.TeamWestLandMarkRules{Begin: 1792399900, End: 1792400100})
		r.Data[gameplay.TeamWestLandRulesKey] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil || len(out.Response.Data.(map[string]any)["logs"].([]gameplay.TeamWestLandLog)) != 1 || len(out.Response.Changed) != 0 {
		t.Fatal("legal query", out, err)
	}
	q.Data.(map[string]any)["account"] = "other"
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("foreign selector", err)
	}
	delete(q.Data.(map[string]any), "account")
	s.RoleID = 12
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("foreign role", err)
	}
	s.RoleID = 11
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal("session after refusal", err)
	}
}
