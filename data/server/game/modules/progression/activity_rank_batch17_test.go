package progression

import (
	"encoding/json"
	"fmt"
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

// Offline inventory: enumerate actual published details and exercise their
// configured rank types without inventing participation or settlement scores.
func TestActivityBatch17RankAudit(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 6, 0, 0, 0, time.UTC) }, ClosedActivities: gameplay.ProductionActivityClosures()}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a := user.Initial("rank-audit-offline")
	a.Set(5001, 29)
	a.Set(1061, 1)
	for id := int64(1); id <= 9000; id++ {
		a.Set(gameplay.Key(2004, id), 1)
	}
	s.LoadOrCreate(a.Account, func() *storage.Role { return a })
	m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerActivities(reg)
	m.registerActivityRankList(reg)
	session := &message.Session{Account: a.Account, RoleID: a.ID, Authenticated: true}
	sequence := int64(0)
	results := []any{}
	for _, raw := range e.ActivityMain(a) {
		main := raw.(map[string]any)
		id := gameconfig.Number(main["activityId"])
		entry := map[string]any{"id": id, "main": main, "queries": []any{}}
		detail, er := e.ActivityDetail(a, id)
		if er != nil {
			entry["detailError"] = er.Error()
			results = append(results, entry)
			continue
		}
		entry["detail"] = detail
		obj := detail.(map[string]any)
		dc, _ := obj["detailConfig"].(map[string]any)
		cc, _ := dc["commonConfig"].(map[string]any)
		seen := map[int64]bool{}
		queries := []any{}
		for _, raw := range cc["rankConfig"].([]any) {
			rank := raw.(map[string]any)
			tid := gameconfig.Number(rank["type"])
			if tid <= 0 || seen[tid] {
				continue
			}
			seen[tid] = true
			sequence++
			args := map[string]any{"activityId": id, "rankType": tid, "bigRankType": int64(0)}
			out, er := reg.Dispatch(session, proto.Request{Sequence: sequence, Module: "rank", Operation: "list", Data: args})
			q := map[string]any{"args": args, "response": out.Response}
			if er != nil {
				q["error"] = er.Error()
			}
			queries = append(queries, q)
		}
		entry["queries"] = queries
		states := []any{}
		stateTypes := []int64{}
		for typ := range seen {
			stateTypes = append(stateTypes, typ)
		}
		switch id {
		case 858:
			stateTypes = []int64{2691}
		case 818:
			stateTypes = []int64{2210, 2211, 2212}
		case 814:
			stateTypes = []int64{1201, 1204, 1205}
		case 864:
			stateTypes = []int64{801}
		}
		for _, typ := range stateTypes {
			sequence++
			args := map[string]any{"activityId": id, "rankType": typ}
			res, er := reg.Dispatch(session, proto.Request{Sequence: sequence, Module: "activity", Operation: "rankState", Data: args})
			item := map[string]any{"args": args, "response": res.Response}
			if er != nil {
				item["error"] = er.Error()
			}
			if (id == 814 || id == 858) && (er != nil || res.Response.Code != nil) {
				t.Fatalf("published reward state refused %d/%d: %+v %v", id, typ, res.Response, er)
			}
			states = append(states, item)
		}
		entry["rewardStates"] = states
		native := [][2]int64{}
		switch id {
		case 813:
			native = [][2]int64{{1601, 0}, {1602, 1}, {1602, 2}, {1602, 3}, {1603, 0}, {1604, 1}, {1604, 2}, {1604, 3}, {1605, 0}}
		case 815:
			native = [][2]int64{{1, 147}, {2, 147}, {2, 0}, {1, 227}, {2, 227}}
		case 818:
			native = [][2]int64{{2210, 0}, {2211, 0}, {2212, 0}}
		case 814:
			native = [][2]int64{{1201, 0}, {1202, 0}, {1203, 0}, {1205, 0}}
		case 854:
			native = [][2]int64{{2201, 0}, {2202, 0}, {2203, 0}}
		case 863:
			native = [][2]int64{{1, 0}, {2, 0}, {5, 0}}
		case 859:
			native = [][2]int64{{1, 230}, {2, 230}}
		}
		nativeQueries := []any{}
		for _, pair := range native {
			sequence++
			args := map[string]any{"activityId": id, "rankType": pair[0], "bigRankType": pair[1]}
			out, er := reg.Dispatch(session, proto.Request{Sequence: sequence, Module: "rank", Operation: "list", Data: args})
			n := map[string]any{"args": args, "response": out.Response}
			if er != nil {
				n["error"] = er.Error()
			}
			nativeQueries = append(nativeQueries, n)
			if (id == 813 || id == 815) && (er != nil || out.Response.Code != nil) {
				t.Fatalf("native rank refused %v: %+v %v", args, out.Response, er)
			}
		}
		entry["nativeQueries"] = nativeQueries
		results = append(results, entry)
	}
	if path := os.Getenv("RANK_AUDIT_OUT"); path != "" {
		b, er := json.MarshalIndent(results, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
	fmt.Println("rank audit activity details:", len(results))
}
