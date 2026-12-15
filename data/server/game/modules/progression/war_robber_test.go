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

func TestWarRobberRegisteredNative(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	prefix := fmt.Sprintf("mass-wire-%d", time.Now().UnixNano())
	world, p1, p2 := prefix+"-world", prefix+"-1", prefix+"-2"
	inits := map[string]func() *storage.Role{}
	for _, acc := range []string{world, p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"} {
		inits[acc] = func() *storage.Role { return user.Initial(acc) }
	}
	roles, err := store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 5, Leader: rs[p1].ID, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range []string{p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"} {
			r := rs[acc]
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc}
			r.Set(1052, 1)
			r.Set(3061, now.Unix()-8*86400)
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			r.Set(gameplay.Key(2004, 5077), true)
			r.Set(gameplay.Key(2021, 1), 101)
			r.Set(gameplay.Key(90041, 1), 100000000)
			r.Set(gameplay.Key(13005, 110346), 10)
			r.Set(gameplay.Key(13005, 101040), 40)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		raw, er := json.Marshal(u)
		if er != nil {
			return er
		}
		if rs[world].Data == nil {
			rs[world].Data = map[string]json.RawMessage{}
		}
		rs[world].Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerWarRobber(reg, world)
	m.registerWarRecord(reg, world)
	reg.DrainPushes = m.Context.Drain
	session := &message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}
	seq := int64(1)
	call := func(op string, data any) message.Result {
		t.Helper()
		q := proto.Request{Sequence: seq, Module: "war", Operation: op, Data: data}
		seq++
		v, er := reg.Dispatch(session, q)
		if er != nil {
			t.Fatal(er)
		}
		if v.Response.Code != nil {
			t.Fatalf("%s refused %+v", op, v.Response)
		}
		v.Pushes = append(v.Pushes, reg.DrainPushes(session)...)
		return v
	}
	fight := call("fightRobber", map[string]any{"pathList": []any{int64(2001)}, "soldierType": int64(1), "targetRobber": int64(1), "posTid": int64(24), "count": int64(100000000)})
	now = now.Add(60 * time.Second)
	settle := call("settleRobber", map[string]any{})
	records := call("getRecord", map[string]any{})
	encoded, er := json.Marshal(records.Response.Data)
	if er != nil {
		t.Fatal(er)
	}
	var decoded struct {
		Self []struct {
			Robber *struct {
				Tid int64 `json:"tid"`
			} `json:"robber"`
			Attack any `json:"cityAtk"`
		} `json:"selfRecordL"`
	}
	if er = json.Unmarshal(encoded, &decoded); er != nil || len(decoded.Self) != 1 || decoded.Self[0].Robber == nil || decoded.Self[0].Robber.Tid != 1 || decoded.Self[0].Attack != nil {
		t.Fatalf("getRecord native robber %s %v", encoded, er)
	}
	sweep := call("sweepRobber", map[string]any{"robberTid": int64(1), "cityTid": int64(2001), "count": int64(1)})
	saved, er := store.LoadOrCreate(p1, inits[p1])
	if er != nil || gameplay.Get(saved, gameplay.Key(13005, 110365)) != 2000000 {
		t.Fatalf("assets %v", er)
	}
	wire := map[string]any{"fight": fight, "settle": settle, "sweep": sweep}
	raw, er := json.MarshalIndent(wire, "", "  ")
	if er != nil {
		t.Fatal(er)
	}
	if er = os.WriteFile("../../../../artifacts/fast-a-candidate/robber-wire.json", raw, 0600); er != nil {
		t.Fatal(er)
	}
}
