package progression

import (
	"encoding/json"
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

// No auction state, period bindings or generated lands are injected here. Real
// registry requests create them from the catalog and the ordinary union roster.
func TestLocalEvergrandeAuctionProductionAndPersistence(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792980300, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sessions := []*message.Session{}
	for i, account := range []string{"local-auction-a", "local-auction-b"} {
		r, er := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = int64(91001 + i)
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 6000), 1)
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	_, err = st.Transaction(unionAccount, func() *storage.Role {
		return &storage.Role{Account: unionAccount, ID: 9000000000003, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		u := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{}}
		for i, s := range sessions {
			uid := int64(71 + i)
			u.Guilds[uid] = &gameplay.UnionData{ID: uid, Members: map[int64]gameplay.UnionMember{s.RoleID: {ID: s.RoleID, Account: s.Account, Job: 1}}}
		}
		b, er := json.Marshal(u)
		r.Data = map[string]json.RawMessage{"unions": b}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	seq := int64(1)
	reconnect := func() {
		ctx.Store = st
		for i, old := range sessions {
			sessions[i] = &message.Session{Account: old.Account, RoleID: old.RoleID, Authenticated: true}
		}
		t.Log("Store reopened; both guild participants use fresh authenticated Sessions")
	}
	call := func(s *message.Session, op string, args any, success bool) map[string]any {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "evergrande", Operation: op, Data: args})
		if er != nil {
			t.Fatal(er)
		}
		if (out.Response.Code == nil) != success {
			t.Fatalf("%s success=%v: %#v", op, success, out.Response)
		}
		if !success {
			return nil
		}
		return out.Response.Data.(map[string]any)
	}
	data := call(sessions[0], "getCurBidRoundInfo", nil, true)
	for _, s := range sessions {
		r, _ := st.LoadOrCreate(s.Account, func() *storage.Role { return nil })
		if gameplay.Get(r, gameplay.Key(13005, 156103)) != 10000 {
			t.Fatal("initial coin not granted exactly once to each participant")
		}
	}
	round := data["bidRoundInfo"].(map[string]any)
	lands := round["bidLandInfoList"].([]any)
	if len(lands) != 3 {
		t.Fatal(lands)
	}
	land := lands[0].(map[string]any)
	uid := land["landUid"].(int64)
	cfgID := land["landCfgId"].(int64)
	if cfg.Get("EvergrandeLand", cfgID) == nil || cfg.Get("EvergrandeLandName", land["landNameId"].(int64)) == nil {
		t.Fatal("generated unknown catalog land")
	}
	call(sessions[0], "playerBid", map[string]any{"activityId": 865, "landUid": uid}, true)
	call(sessions[1], "playerBid", map[string]any{"activityId": 865, "landUid": uid}, true)
	call(sessions[0], "playerBid", map[string]any{"activityId": 865, "landUid": uid}, false)
	before, _ := st.LoadOrCreate(sessions[0].Account, func() *storage.Role { return nil })
	if gameplay.Get(before, 4181) != 4 {
		t.Fatal("bid did not consume a durable attempt")
	}
	// Same wire sequence must return the receipt without another deduction.
	replaySeq := seq + 1
	seq = replaySeq
	req := proto.Request{Sequence: replaySeq, Module: "evergrande", Operation: "playerBid", Data: map[string]any{"activityId": 865, "landUid": lands[1].(map[string]any)["landUid"]}}
	for i := 0; i < 2; i++ {
		out, er := reg.Dispatch(sessions[0], req)
		if er != nil || out.Response.Code != nil {
			t.Fatal("receipt", out.Response, er)
		}
	}
	after, _ := st.LoadOrCreate(sessions[0].Account, func() *storage.Role { return nil })
	if gameplay.Get(after, 4181) != 3 {
		t.Fatal("receipt double debit")
	}
	end := round["roundEndTime"].(int64)
	now = time.Unix(end, 0)
	history := call(sessions[0], "getUnionBidHistory", nil, true)["bidRoundInfoList"].([]any)
	if len(history) != 1 {
		t.Fatal(history)
	}
	result := call(sessions[0], "getUnionBidResult", map[string]any{"unionId": 71}, true)["landCfgIds"].([]int64)
	if len(result) != 2 {
		t.Fatal("winning land not persisted", result)
	}
	loser, _ := st.LoadOrCreate(sessions[1].Account, func() *storage.Role { return nil })
	if gameplay.Get(loser, 4181) != 5 {
		t.Fatal("losing attempt not refunded")
	}
	call(sessions[0], "getLandBidInfo", map[string]any{"landUid": uid}, false)
	call(sessions[0], "getPlayerBidHistory", nil, true)
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	reconnect()
	result = call(sessions[0], "getUnionBidResult", map[string]any{"unionId": 71}, true)["landCfgIds"].([]int64)
	if len(result) != 2 {
		t.Fatal("restart lost settlement")
	}
	again, _ := st.LoadOrCreate(sessions[1].Account, func() *storage.Role { return nil })
	if gameplay.Get(again, 4181) != 5 {
		t.Fatal("settlement refunded twice")
	}
	round2 := call(sessions[0], "getCurBidRoundInfo", nil, true)["bidRoundInfo"].(map[string]any)
	if round2["bidLandInfoList"].([]any)[0].(map[string]any)["landCfgId"] == cfgID {
		t.Fatal("land rotation did not advance")
	}
	// Production business entry must share the same principal and persist actual purchases.
	entry := call(sessions[0], "enter", nil, true)
	if entry["detail"].(map[string]any)["buff"] != int64(0) || entry["detail"].(map[string]any)["endBuff"] != int64(0) {
		t.Fatal("native no-word buff must use integer zero", entry)
	}
	if path := os.Getenv("EVERGRANDE_BUSINESS_CHECK_OUTPUT"); path != "" {
		raw, er := json.Marshal(entry)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	call(sessions[0], "enter", nil, true)
	readCoin := func(s *message.Session) int64 {
		r, _ := st.LoadOrCreate(s.Account, func() *storage.Role { return nil })
		return gameplay.Get(r, gameplay.Key(13005, 156103))
	}
	if readCoin(sessions[0]) != 10000 || readCoin(sessions[1]) != 10000 {
		t.Fatal("reentry/restart duplicated initial capital")
	}
	call(sessions[0], "welcome", nil, true)
	call(sessions[0], "select", map[string]any{"index": 99}, false)
	call(sessions[0], "select", map[string]any{"index": 0}, true)
	bought := readCoin(sessions[0])
	if bought >= 10000 {
		t.Fatal("purchase did not debit real currency")
	}
	call(sessions[0], "select", map[string]any{"index": 0}, false)
	call(sessions[0], "next", nil, true)
	call(sessions[0], "next", nil, false)
	call(sessions[0], "activateBuff", nil, true)
	call(sessions[0], "activateBuff", nil, false)
	call(sessions[0], "welcome", nil, true)
	call(sessions[0], "select", map[string]any{"index": 0}, true)
	sold := readCoin(sessions[0])
	if sold <= 10000 {
		t.Fatal("sale not credited")
	}
	call(sessions[0], "next", nil, true)
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	reconnect()
	call(sessions[0], "enter", nil, true)
	if readCoin(sessions[0]) != sold || readCoin(sessions[1]) != 10000 {
		t.Fatal("business restart reset principal or changed another role")
	}
	call(sessions[0], "welcome", nil, true)
	call(sessions[0], "select", map[string]any{"index": 0}, true)
	call(sessions[0], "next", nil, true)
	call(sessions[0], "gowork", map[string]any{"id": 2, "type": 1}, true)
	call(sessions[0], "gowork", map[string]any{"id": 2, "type": 1}, false)
	for i := 0; i < 8; i++ {
		call(sessions[0], "welcome", nil, true)
		call(sessions[0], "select", map[string]any{"index": 0}, true)
		call(sessions[0], "next", nil, true)
	}
	// Re-encode the consumer payload to verify native lower-case estate fields.
	detail := call(sessions[0], "enter", nil, true)["detail"]
	raw, _ := json.Marshal(detail)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	found := false
	for _, rawEstate := range decoded["estates"].([]any) {
		estate := rawEstate.(map[string]any)
		if estate["id"].(float64) == 2 {
			found = true
			if estate["beginCompletionRound"].(float64) != -1 {
				t.Fatal("configured construction duration did not settle", estate)
			}
		}
	}
	if !found {
		t.Fatal("construction estate disappeared")
	}
	call(sessions[0], "modifyHosting", map[string]any{"activityId": 865, "unionId": 71, "memberId": sessions[0].RoleID, "type": 1, "oldState": 0}, true)
	call(sessions[0], "modifyHosting", map[string]any{"activityId": 865, "unionId": 71, "memberId": sessions[0].RoleID, "type": 2, "oldState": 1}, true)
	recordArgs := map[string]any{"activityId": 865, "unionId": 71}
	call(sessions[0], "hostingRecord", recordArgs, true)
	readCount := func() int64 {
		r, _ := st.LoadOrCreate(sessions[0].Account, func() *storage.Role { return nil })
		return gameplay.Get(r, 4181)
	}
	if readCount() != 2 {
		t.Fatal("hosting failed to consume actual attempt", readCount())
	}
	call(sessions[0], "hostingRecord", recordArgs, true)
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	reconnect()
	records := call(sessions[0], "hostingRecord", recordArgs, true)["records"].([]map[string]any)
	if len(records) != 1 || readCount() != 2 {
		t.Fatal("hosting replay created duplicate attempt/record", records, readCount())
	}
	if gameconfig.Number(records[0]["type"]) != 1 {
		t.Fatal("hosting did not execute successful bid", records)
	}
	_, err = st.Transaction(sessions[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error {
		raw, er := e.GenericActivityDetail(r, 865)
		if er != nil {
			return er
		}
		d := raw.(map[string]any)
		cc := d["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
		if len(cc["paramConfig"].([]any)) < 12 || len(cc["conditionConfig"].([]any)) < 1 {
			t.Fatal("native activity detail missing required params/fund")
		}
		condition := d["conditionDataList"].([]any)[0].(map[string]any)
		if condition["value"] == "0" {
			t.Fatal("real welcomes not reflected in fund progress")
		}
		if cc["conditionConfig"].([]any)[0].(map[string]any)["extendParam"] != "1" {
			t.Fatal("native fund discriminator missing")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rankCall := func(mod, op string, args map[string]any, want bool) any {
		seq++
		out, er := reg.Dispatch(sessions[0], proto.Request{Sequence: seq, Module: mod, Operation: op, Data: args})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("rank %s %s %+v %v", mod, op, out.Response, er)
		}
		return out.Response.Data
	}
	for _, tid := range []int64{1101, 1102} {
		got := rankCall("rank", "list", map[string]any{"activityId": 865, "rankType": tid, "bigRankType": 223}, true).(*gameplay.ActivityRankListResult)
		if got.RankMsg.MyRank != 1 {
			t.Fatal("native local rank missing real winner", tid, got)
		}
		rankCall("activity", "getCommonRankReward", map[string]any{"activityId": 865, "rankType": tid}, false)
	}
	// The existing public activity schedule supplies the real end time.
	role, _ := st.LoadOrCreate(sessions[0].Account, nil)
	d, er := e.GenericActivityDetail(role, 865)
	if er != nil {
		t.Fatal(er)
	}
	cc := d.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	now = time.Unix(gameconfig.Number(cc["mainConfig"].(map[string]any)["endTime"])/1000+1, 0)
	for _, tid := range []int64{1101, 1102} {
		rankCall("activity", "getCommonRankReward", map[string]any{"activityId": 865, "rankType": tid}, true)
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	reconnect()
	for _, tid := range []int64{1101, 1102} {
		rankCall("activity", "getCommonRankReward", map[string]any{"activityId": 865, "rankType": tid}, false)
	}
	t.Log("PASS: 2 accounts / 2 ordinary guild rosters; production-generated lands, bids, settlement/refund, purchase/sale payout, construction, hosting, native 1101/1102 ranking, independent settlement awards and fresh-session restart")
}
