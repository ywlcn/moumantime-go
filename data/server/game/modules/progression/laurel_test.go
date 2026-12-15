package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestLaurelRegisteredNativeConsumer(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	account := "laurel-native-consumer"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(5001, 29)
		r.Set(gameplay.Key(13005, 110356), 10)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(2004, 6151)) == 0 {
		t.Fatal("laurel not naturally unlocked")
	}
	detail, err := e.GenericActivityDetail(r, gameplay.LaurelActivityID)
	if err != nil {
		t.Fatal(err)
	}
	dc := detail.(map[string]any)["detailConfig"].(map[string]any)
	common := dc["commonConfig"].(map[string]any)
	main := common["mainConfig"].(map[string]any)
	if main["type"] != int(250) || main["activityId"] != gameplay.LaurelActivityID {
		t.Fatal("native activity binding", main)
	}
	params := map[string]string{}
	for _, raw := range common["paramConfig"].([]any) {
		row := raw.(map[string]any)
		params[row["param"].(string)] = row["value"].(string)
	}
	if params["OSMANTHUS_LOTTERY_COST"] != "110356=1|110356=5" || len(strings.Split(params["OSMANTHUS_FIXED_REWARD"], ";")) != 5 || params["OSMANTHUS_RECORD_SUP"] != "100" || params["OSMANTHUS_EXCHANGE_SCORE_ITEM_ID"] != "110355" {
		t.Fatal("native parameter parser contract", params)
	}
	var unique map[string][]map[string]any
	if json.Unmarshal([]byte(dc["uniqueConfig"].(string)), &unique) != nil || len(unique["rewardConfig"]) != 5 {
		t.Fatal("reward preview config")
	}
	for _, row := range unique["rewardConfig"] {
		if row["quality"] == nil || row["weight"] == nil || !strings.Contains(row["reward"].(string), "=") {
			t.Fatal("native reward parser", row)
		}
	}
	for _, raw := range common["mallConfig"].([]any) {
		row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
		if row["shopType"] != int64(303) && row["shopType"] != int64(304) {
			t.Fatal("native mall tab", row)
		}
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerLaurel(reg)
	sess := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, args any, want bool) map[string]any {
		t.Helper()
		seq++
		q := proto.Request{Sequence: seq, Module: "laurel", Operation: op, Data: args}
		out, er := reg.Dispatch(sess, q)
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatal(op, er, out.Response.Code)
		}
		if !want {
			return nil
		}
		if op == "prayer" || op == "openBox" {
			if replay, er := reg.Dispatch(sess, q); er != nil || replay.Response.Code != nil {
				t.Fatal("native replay", op, er)
			}
		}
		return out.Response.Data.(map[string]any)
	}
	initial := call("getActivityInfo", nil, true)
	if initial["osmanthusQuality"] != int64(1) || initial["osmanthusCount"] != int64(0) || len(initial["boxes"].([]gameplay.LaurelBox)) != 0 {
		t.Fatal("initial native fields", initial)
	}
	call("prayer", map[string]any{"ten": "true"}, false)
	prayer := call("prayer", map[string]any{"ten": true}, true)
	if prayer["ten"] != true || len(prayer["boxes"].([]gameplay.LaurelBox)) != 5 {
		t.Fatal("native prayer fields", prayer)
	}
	call("openBox", map[string]any{"boxId": int64(-1)}, false)
	settled := false
	for box := int64(0); box < 5; box++ {
		out := call("openBox", map[string]any{"boxId": box}, true)
		info := out["boxInfo"].(gameplay.LaurelBox)
		if !info.Open || info.EffectID < 1 || info.EffectID > 7 || out["osmanthusCount"] == nil || out["osmanthusQuality"] == nil {
			t.Fatal("native box consumer", out)
		}
		award := out["reward"].(*gameplay.Award)
		if len(award.IDs) > 0 {
			if info.EffectID != 7 || len(award.IDs) != len(award.Counts) {
				t.Fatal("native cut-tree award", out)
			}
			settled = true
			break
		}
	}
	if !settled {
		t.Fatal("prayer did not finish")
	}
	reports := call("getPrizeReports", map[string]any{"count": int64(100)}, true)
	records := reports["records"].([]any)
	if len(records) != 1 {
		t.Fatal("duplicate record from sequence replay", records)
	}
	record := records[0].(map[string]any)
	for _, key := range []string{"playerId", "ten", "osmanthusCount", "osmanthusQuality", "rewards"} {
		if record[key] == nil {
			t.Fatal("native report field missing", key)
		}
	}
	pushes := m.Context.Drain(sess)
	if len(pushes) != 1 || pushes[0].OpCode != 2501004 {
		t.Fatal("settlement push absent/duplicate", pushes)
	}
	body := pushes[0].Data.(map[string]any)
	if body["playerId"] == nil || body["rewards"] == nil {
		t.Fatal("native runText consumer", body)
	}
	if len(m.Context.Drain(sess)) != 0 {
		t.Fatal("notification replay")
	}
}
