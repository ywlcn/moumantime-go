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

func TestWarAbandonRegisteredPushes(t *testing.T) {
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
			r.Set(3061, now.Unix()-8*86400)
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			r.Set(gameplay.Key(2004, 5077), true)
			r.Set(gameplay.Key(2021, 1), 101)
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

	target := int64(0)
	for _, city := range cfg.Tables["WarCity"] {
		if city.N("map") == gameplay.Get(roles[p1], 71041) && city.N("tid") != gameplay.Get(roles[p1], 25041) && city.N("lv") == 1 {
			target = city.N("tid")
			break
		}
	}
	_, err = store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		g := u.Guilds[1]
		m := g.Members[rs[p1].ID]
		m.Job = 1
		g.Members[m.ID] = m
		raw, _ := json.Marshal(u)
		rs[world].Data["unions"] = raw
		_, er = e.WarCommandCommand(rs[world], rs[p1], rs, "appointCommander", gameconfig.Row{"roleId": rs[p1].ID, "up": true})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		raw, _ := json.Marshal(&gameplay.WarTerritory{Cities: map[int64]*gameplay.WarCityBattle{target: {City: target, Round: gameplay.Get(rs[p1], 63041), Owner: 1, NPC: map[int64]int64{}}}})
		rs[world].Data["war:territory"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerWarAbandon(reg, world)
	session := &message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}
	out, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "war", Operation: "deleteCity", Data: map[string]any{"tid": target}})
	if er != nil || out.Response.Code != nil {
		t.Fatal(out, er)
	}
	pushes := ctx.Drain(session)
	if len(pushes) != 2 || pushes[0].OpCode != 80090107 || pushes[1].OpCode != 80090114 {
		t.Fatal("missing city loss notices", pushes)
	}
	if dest := os.Getenv("FAST_A_ABANDON_WIRE"); dest != "" {
		raw, _ := json.Marshal(map[string]any{"response": out.Response, "camps": pushes[0].Data, "notice": pushes[1].Data})
		if er = os.WriteFile(dest, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
