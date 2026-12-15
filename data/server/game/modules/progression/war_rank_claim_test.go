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

func TestWarRankClaimsRegistered(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	prefix := fmt.Sprintf("war-rank-wire-%d", time.Now().UnixNano())
	world, actor := prefix+"w", prefix+"a"
	inits := map[string]func() *storage.Role{}
	for _, acc := range []string{world, actor, prefix + "b", prefix + "c", prefix + "d", prefix + "e"} {
		inits[acc] = func() *storage.Role { return user.Initial(acc) }
	}
	roles, err := store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		start := now.Unix() - 6*86400
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 5, Leader: rs[actor].ID, Members: map[int64]gameplay.UnionMember{}}}}
		for acc, r := range rs {
			if acc == world {
				continue
			}
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: start, Job: 4}
			r.Set(1052, 1)
			r.Set(3061, start)
			r.Set(gameplay.Key(2004, 5006), true)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		city := cfg.Get("WarMap", 1).N("center_city")
		w := &gameplay.WarTerritory{Cities: map[int64]*gameplay.WarCityBattle{city: {City: city, Round: 1, Owner: 1, OccupiedAt: start + 86400, Ownership: []gameplay.WarCityOwnership{{At: start + 86400, Owner: 1}}, RankEvents: []gameplay.WarRankEvent{{At: start + 86400, Role: rs[actor].ID, Union: 1, Score: 1}}}}}
		rs[world].Data = map[string]json.RawMessage{}
		for key, v := range map[string]any{"unions": u, "war:territory": w} {
			raw, er := json.Marshal(v)
			if er != nil {
				return er
			}
			rs[world].Data[key] = raw
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerWarRankClaims(reg, world)
	session := &message.Session{Account: actor, RoleID: roles[actor].ID, Authenticated: true}
	out := map[string]any{}
	seq := int64(1)
	for _, op := range []string{"getRankAward", "gainCenterReward"} {
		data := map[string]any{}
		if op == "getRankAward" {
			data["rankTid"] = int64(2111)
		}
		q := proto.Request{Sequence: seq, Module: "war", Operation: op, Data: data}
		first, er := reg.Dispatch(session, q)
		if er != nil || first.Response.Code != nil {
			t.Fatal(op, first.Response, er)
		}
		out[op] = first.Response.Data
		again, er := reg.Dispatch(session, q)
		if er != nil || again.Response.Code != nil {
			t.Fatal("replay", er)
		}
		seq++
		q.Sequence = seq
		bad, er := reg.Dispatch(session, q)
		if er != nil || bad.Response.Code == nil {
			t.Fatal("repeat accepted")
		}
		seq++
	}
	view, er := m.warRankRequest(session, proto.Request{Sequence: seq, Data: map[string]any{"tid": int64(2111), "count": int64(100), "local": true}}, "rank", world)
	if er != nil || view.Response.Code != nil {
		t.Fatal(view.Response, er)
	}
	out["rank"] = view.Response.Data
	seq++
	bad, er := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "war", Operation: "gainCenterReward", Data: map[string]any{"force": true}})
	if er != nil || bad.Response.Code == nil {
		t.Fatal("extra field accepted")
	}
	raw, er := json.Marshal(out)
	if er != nil {
		t.Fatal(er)
	}
	if er = os.WriteFile("../../../../artifacts/fast-a-candidate/rank-claim-wire.json", raw, 0600); er != nil {
		t.Fatal(er)
	}
}
