package progression

import (
	"encoding/base64"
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

	"github.com/vmihailenco/msgpack/v5"
)

func TestActivityRankListRoutesCommittedRefreshReopenAndWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	day := (now + 28800) / 86400
	period := (day-(day+3)%7)*86400 - 28800
	now = period + 100
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := open()
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerActivityRankList(reg)
	nonce := time.Now().UnixNano()
	server := nonce%1000000000 + 900000
	accounts := []string{fmt.Sprintf("rank-list-wire-%d-a", nonce), fmt.Sprintf("rank-list-wire-%d-b", nonce)}
	ids := []int64{nonce%1000000000 + 1000, nonce%1000000000 + 1001}
	seed := func(index int, level, score int64) {
		t.Helper()
		_, err := store.Transaction(accounts[index], func() *storage.Role { return user.Initial(accounts[index]) }, func(r *storage.Role) error {
			r.ID = ids[index]
			r.Set(1061, server)
			r.Set(5001, level)
			r.Set(gameplay.Key(2004, 5019), 1)
			r.Set(gameplay.Key(2004, 975), 1)
			if r.State == nil {
				r.State = map[string]int64{}
			}
			r.State["petFight:period"] = period
			r.Set(3115, score)
			return e.GenericActivityObserve(r)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed(0, 5, 10)
	seed(1, 9, 20)
	session := &message.Session{Account: accounts[0], RoleID: ids[0], Authenticated: true}
	wires := map[string]string{}
	call := func(key string, args map[string]any, want bool) *gameplay.ActivityRankListResult {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 53, Module: "rank", Operation: "list", Data: args})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", key, out, err)
		}
		if !want {
			return nil
		}
		b, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(b)
		data, ok := out.Response.Data.(*gameplay.ActivityRankListResult)
		if !ok {
			t.Fatalf("rank data type %T", out.Response.Data)
		}
		return data
	}
	data := call("generic", map[string]any{"activityId": 802, "rankType": 1, "bigRankType": nil}, true)
	if data.RankMsg.MyRank != 2 || data.RankMsg.MyValue != "5" {
		t.Fatal(data)
	}
	data = call("pet", map[string]any{"activityId": 809, "rankType": 411}, true)
	if data.RankMsg.MyRank != 2 || data.RankMsg.MyValue != "10" {
		t.Fatal(data)
	}
	call("unsupportedUnion", map[string]any{"activityId": 802, "rankType": 2}, false)
	call("unsupportedPartition", map[string]any{"activityId": 802, "rankType": 1, "bigRankType": 1}, false)
	call("unknownActivity", map[string]any{"activityId": 999, "rankType": 1}, false)
	call("unknownField", map[string]any{"activityId": 802, "rankType": 1, "count": 100}, false)
	seed(1, 1, 1)
	// Display-only ranking may retain the prior committed peer snapshot for
	// two seconds. Reward/settlement code continues using RankingRoles directly.
	time.Sleep(2100 * time.Millisecond)
	data = call("refreshed", map[string]any{"activityId": 802, "rankType": 101, "bigRankType": 0}, true)
	if data.RankMsg.MyRank != 1 {
		t.Fatal("display snapshot exceeded TTL after peer committed", data)
	}
	reopened := open()
	defer reopened.Close()
	ctx.Store = reopened
	data = call("reopened", map[string]any{"activityId": 802, "rankType": 1}, true)
	if data.RankMsg.MyRank != 1 || data.RankMsg.MyValue != "5" {
		t.Fatal("reopen rank changed", data)
	}
	if file := os.Getenv("SHIGUANG_ACTIVITY_RANK_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
