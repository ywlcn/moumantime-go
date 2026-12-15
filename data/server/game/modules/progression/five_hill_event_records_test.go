package progression

import (
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFiveHillEventRecordsNativeRouteAndReopen(t *testing.T) {
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	world := "\x00system/five-hill/863/1"
	social := gameplay.FiveHillSocial{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, Members: map[int64]gameplay.FiveHillSocialMember{11: {Account: "reader", Team: 1}}, Teams: map[int64][]int64{1: {11}}}
	archive := gameplay.FiveHillEventArchive{Begin: 800, Records: map[int64][]gameplay.FiveHillArchivedEvent{11: {{TimeSec: 900, Record: gameplay.FiveHillEventRecord{EventCfgID: 1, Points: 3, Score: 5, AwardData: &gameplay.Award{IDs: []int64{1}, Counts: []int64{2}}}}, {TimeSec: 950, Record: gameplay.FiveHillEventRecord{EventCfgID: 2, Points: 2, Score: -1, FogTime: 10}}}}}
	_, err = st.Transaction(world, func() *storage.Role { return &storage.Role{ID: 9000000000863, Account: world} }, func(r *storage.Role) error {
		p, _ := json.Marshal(social)
		a, _ := json.Marshal(archive)
		r.Data = map[string]json.RawMessage{gameplay.FiveHillSocialKey: p, gameplay.FiveHillEventArchiveKey: a}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Transaction("reader", func() *storage.Role { return user.Initial("reader") }, func(r *storage.Role) error { r.ID = 11; r.Set(1061, 1); r.Set(gameplay.Key(2004, 5037), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c := &message.Context{Store: st, Engine: &gameplay.Engine{Now: func() time.Time { return time.Unix(1000, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: c}).RegisterHandlers(reg)
	s := &message.Session{Account: "reader", RoleID: 11, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "fiveHill", Operation: "getFiveHillLogList", Data: map[string]any{"activityId": int64(863)}}
	out, err := reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	if len(out.Response.Changed) > 0 || len(out.Pushes) > 0 {
		t.Fatal("query changed role")
	}
	wire, err := msgpack.Marshal(out.Response.Data)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err = msgpack.Unmarshal(wire, &decoded); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("FIVE_HILL_EVENT_FIXTURE_OUT"); path != "" {
		raw, _ := json.Marshal(decoded)
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	q.Data.(map[string]any)["targetPlayerId"] = 12
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("selector accepted", out, err)
	}
	delete(q.Data.(map[string]any), "targetPlayerId")
	s.RoleID = 12
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("wrong role accepted", out, err)
	}
	s.RoleID = 11
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal("refusal broke session", out, err)
	}
}
