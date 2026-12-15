package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFiveHillSocialFrozenScopeAndExpiry(t *testing.T) {
	e := &Engine{Now: func() time.Time { return time.Unix(1000, 0) }}
	a := &storage.Role{ID: 11, Account: "one", Attributes: map[string]any{}}
	a.Set(1061, 1)
	a.Set(Key(2004, 5037), 1)
	w := &storage.Role{ID: 9000000000863, Account: "world"}
	p := FiveHillSocial{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, Members: map[int64]FiveHillSocialMember{11: {Account: "one", Team: 1}, 12: {Account: "two", Team: 1}, 21: {Account: "other-team", Team: 2}}, Teams: map[int64][]int64{1: {11, 12}, 2: {21}}, Requests: []FiveHillHelpRequest{{AskedAt: 900, Info: FiveHillFogInfo{PlayerID: 11, EndTime: 1100}}, {AskedAt: 950, Info: FiveHillFogInfo{PlayerID: 12, EndTime: 1050}}, {AskedAt: 900, Info: FiveHillFogInfo{PlayerID: 12, EndTime: 990}}, {AskedAt: 900, Info: FiveHillFogInfo{PlayerID: 21, EndTime: 1150}}}}
	_ = writePrivate(w, FiveHillSocialKey, p)
	before, _ := json.Marshal([]*storage.Role{w, a})
	result, err := e.FiveHillSocialQuery(w, a, 863, "getFogAssistList")
	if err != nil {
		t.Fatal(err)
	}
	list := result.(map[string]any)["fogInfoList"].([]FiveHillFogInfo)
	if len(list) != 2 || list[0].PlayerID != 12 || list[1].PlayerID != 11 {
		t.Fatal("other team/expired leaked", list)
	}
	after, _ := json.Marshal([]*storage.Role{w, a})
	if string(before) != string(after) {
		t.Fatal("query mutated records")
	}
	result, err = e.FiveHillSocialQuery(w, a, 863, "getTeamMateIdList")
	if err != nil || len(result.(map[string]any)["teamMateIdList"].([]int64)) != 2 {
		t.Fatal(result, err)
	}
	// Current union changes do not rewrite the authoritative team snapshot.
	a.Set(13003, 999)
	if _, err = e.FiveHillSocialQuery(w, a, 863, "getTeamMateIdList"); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*FiveHillSocial){
		"wrong server":               func(p *FiveHillSocial) { p.Server = 2 },
		"wrong account":              func(p *FiveHillSocial) { p.Members[11] = FiveHillSocialMember{Account: "other", Team: 1} },
		"foreign roster member":      func(p *FiveHillSocial) { p.Teams[1] = append(p.Teams[1], 21) },
		"duplicate member":           func(p *FiveHillSocial) { p.Teams[1] = append(p.Teams[1], 11) },
		"not in roster":              func(p *FiveHillSocial) { p.Teams[1] = []int64{12} },
		"future help":                func(p *FiveHillSocial) { p.Requests[0].AskedAt = 1001 },
		"duplicate active help":      func(p *FiveHillSocial) { p.Requests = append(p.Requests, p.Requests[0]) },
		"unknown monster appearance": func(p *FiveHillSocial) { p.Requests[0].Info.MonsterID = 1; p.Requests[0].Info.EventID = 99999 },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(p)
			var q FiveHillSocial
			_ = json.Unmarshal(raw, &q)
			change(&q)
			_ = writePrivate(w, FiveHillSocialKey, q)
			if _, er := e.FiveHillSocialQuery(w, a, 863, "getFogAssistList"); !IsRefusal(er) {
				t.Fatal(er)
			}
		})
	}
	p.Requests = nil
	_ = writePrivate(w, FiveHillSocialKey, p)
	result, err = e.FiveHillSocialQuery(w, a, 863, "getFogAssistList")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	if string(raw) != "{\"fogInfoList\":[]}" {
		t.Fatal(string(raw))
	}
	e.Now = func() time.Time { return time.Unix(1300, 0) }
	if _, err = e.FiveHillSocialQuery(w, a, 863, "getTeamMateIdList"); !IsRefusal(err) {
		t.Fatal("expired period accepted")
	}
}
