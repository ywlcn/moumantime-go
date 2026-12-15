package progression

import (
	"encoding/base64"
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

	"github.com/vmihailenco/msgpack/v5"
)

func TestUnionMetadataRoutesAndRankSummaryWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerUnionMetadata(reg)
	m.registerRankSummary(reg)
	account := "metadata-wire"
	actor, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: actor.ID, Authenticated: true}
	_, err = store.TransactionMany(map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, unionAccount: unionInitial}, func(roles map[string]*storage.Role) error {
		r := roles[account]
		r.Set(7001, "原名")
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 116), 1)
		r.Set(gameplay.Key(13005, 110063), 1)
		r.Set(1052, 1000001)
		u := gameplay.UnionRegistry{NextID: 1000001, Guilds: map[int64]*gameplay.UnionData{1000001: {ID: 1000001, Level: 1, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: account, Job: 1}}}}}
		b, err := json.Marshal(u)
		if err != nil {
			return err
		}
		roles[unionAccount].Data = map[string]json.RawMessage{"unions": b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wires := map[string]string{}
	call := func(module, op string, data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 37, Module: module, Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s.%s result=%+v err=%v", module, op, out, err)
		}
		if want {
			b, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(b)
		}
		return out
	}
	call("union", "rename", map[string]any{"prefix": "过长了", "name": "一"}, false)
	call("union", "rename", map[string]any{"prefix": "秦", "name": "一"}, true)
	names := call("union", "getSameNameList", nil, true).Response.Data.([]string)
	if len(names) != 1 || names[0] != "秦一" {
		t.Fatal(names)
	}
	cache := call("union", "localCache", nil, true).Response.Data.(*gameplay.UnionLocalCache)
	if cache.Trophies == nil || len(cache.Trophies) != 0 || cache.MonthHonor != 0 {
		t.Fatal(cache)
	}
	_, err = store.Transaction(unionAccount, unionInitial, func(shared *storage.Role) error {
		b, err := json.Marshal(gameplay.UnionMetadataRegistry{1000001: {Prefix: "秦", CountPeriod: now.Unix(), MaxCount: 1, Month: 202610, MonthHonor: 12, Trophies: []gameplay.UnionTrophy{{TrophyTid: 160002, At: now.UnixMilli()}}}})
		if err != nil {
			return err
		}
		shared.Data[gameplay.UnionMetadataKey] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	cache = call("union", "localCache", nil, true).Response.Data.(*gameplay.UnionLocalCache)
	if len(cache.Trophies) != 1 || cache.MonthHonor != 12 {
		t.Fatal("durable trophy cache", cache)
	}
	call("union", "rename", map[string]any{"prefix": "秦", "name": "二"}, false)
	// An existing real participant score is snapshotted before its settlement.
	_, err = store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		b, err := json.Marshal(gameplay.ActivityProgress{Period: now.Unix(), Joined: true, Score: 9})
		if err != nil {
			return err
		}
		if r.Data == nil {
			r.Data = map[string]json.RawMessage{}
		}
		r.Data["activity:802"] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(6*24*time.Hour + time.Second)
	summary := call("rankSummary", "getSummary", nil, true).Response.Data.(*gameplay.RankSummaryResult)
	if len(summary.SummaryInfoList) != 1 || summary.SummaryInfoList[0].EntityID != actor.ID {
		t.Fatal(summary)
	}
	if file := os.Getenv("SHIGUANG_UNION_METADATA_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
