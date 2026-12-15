package progression

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestInventExhibitionRealResearchConcurrentEffectsRollbackAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("invent-exhibition-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	var generated []gameplay.InventPublic
	role, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 6400), true)
		r.Set(1061, int64(time.Now().UnixNano()%100000000+700000000))
		if er := e.InventPrepare(r); er != nil {
			return er
		}
		// Constrain a private test catalog's candidate pool to actual cfg rows. Every
		// persisted instance still comes through real blueprint/material research.
		var blueprint int64
		for _, row := range cfg.Tables["InventBlueprint"] {
			if row.N("type") == 1 && cfg.Get("Item", row.N("tid")).N("quality") == 2 {
				blueprint = row.N("tid")
				break
			}
		}
		if blueprint == 0 {
			return errors.New("missing actual type1 blueprint")
		}
		if er := e.GrantInventBlueprint(r, gameplay.NewAward(), blueprint, 3, false); er != nil {
			return er
		}
		bp := cfg.Get("InventBlueprint", blueprint)
		for i, raw := range bp.A("research_cost_item") {
			r.Set(gameplay.Key(13005, gameconfig.Number(raw)), 3*gameconfig.Number(bp.A("research_cost_count")[i]))
		}
		original := cfg.Tables["Invent"]
		defer func() { cfg.Tables["Invent"] = original }()
		var first, second gameconfig.Row
		for _, row := range original {
			if row.N("type") == 1 && row.N("quality") == 3 {
				if row.N("slot_type") == 1 {
					first = row
				}
				if row.N("slot_type") == 2 {
					second = row
				}
			}
		}
		for _, row := range []gameconfig.Row{first, first, second} {
			cfg.Tables["Invent"] = []gameconfig.Row{row}
			out, er := e.InventResearch(r, blueprint, 1, false)
			if er != nil {
				return er
			}
			generated = append(generated, out.(map[string]any)["list"].([]any)[0].(map[string]any)["invent"].(gameplay.InventPublic))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	registry := func(s *storage.Store) *message.Registry {
		r := message.NewRegistry()
		(&Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}).registerInventExhibition(r)
		return r
	}
	ra, rb := registry(a), registry(b)
	wires := map[string][]byte{}
	bootstrap, er := e.InventSnapshot(role)
	if er != nil {
		t.Fatal(er)
	}
	wires["bootstrap"], er = msgpack.Marshal(proto.Push{Sequence: -3, OpCode: 612054, Data: bootstrap})
	if er != nil {
		t.Fatal(er)
	}
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 41, Module: "invent", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) message.Result {
		t.Helper()
		out, er := call(ra, op, data)
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, er)
		}
		if success {
			wires[op], er = msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
			wires[op+":sync"], er = msgpack.Marshal(out.Pushes[len(out.Pushes)-1])
			if er != nil {
				t.Fatal(er)
			}
		}
		return out
	}
	load := func(s *storage.Store) *storage.Role {
		t.Helper()
		r, er := s.LoadOrCreate(account, initial)
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	slot := map[string]any{"inventId": generated[0].ID, "typeTid": int64(1), "slotTid": int64(1)}
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out, er := call(reg, "exhibit", slot)
			results <- er == nil && out.Response.Code == nil
		}(i)
	}
	wg.Wait()
	close(results)
	for ok := range results {
		if !ok {
			t.Fatal("same owned exhibit retry not idempotent")
		}
	}
	check("exhibit", slot, true)
	check("exhibit", map[string]any{"inventId": generated[1].ID, "typeTid": int64(1), "slotTid": int64(1)}, false)
	check("replaceExhibit", map[string]any{"inventId": generated[2].ID, "typeTid": int64(1), "slotTid": int64(1)}, false)
	initialPower, er := e.InventPower(load(b))
	if er != nil || initialPower != generated[0].Power {
		t.Fatal("actual exhibit power missing", initialPower, er)
	}
	before, _ := json.Marshal(load(a))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if er := e.InventExhibit(r, "replaceExhibit", generated[1].ID, 1, 1); er != nil {
			return er
		}
		return errors.New("injected exchange abort")
	})
	after, _ := json.Marshal(load(b))
	if err == nil || string(before) != string(after) {
		t.Fatal("exhibition rollback leaked")
	}
	check("replaceExhibit", map[string]any{"inventId": generated[1].ID, "typeTid": int64(1), "slotTid": int64(1)}, true)
	if p, er := e.InventPower(load(a)); er != nil || p != generated[1].Power {
		t.Fatal("replacement stacked old power", p, er)
	}
	for _, v := range []gameplay.InventPublic{generated[0], generated[2]} {
		check("activateBook", map[string]any{"inventTid": v.Tid}, true)
		check("activateBook", map[string]any{"inventTid": v.Tid}, true)
	}
	check("activateBook", map[string]any{"inventTid": int64(72)}, false)
	check("claimBookMilestone", map[string]any{"milestoneTid": int64(2)}, false)
	check("claimBookMilestone", map[string]any{"milestoneTid": int64(1)}, true)
	check("claimBookMilestone", map[string]any{"milestoneTid": int64(1)}, true)
	effects := map[int64]int64{}
	if er = e.InventEffects(load(a), func(id, arg, value int64) error { effects[id] += value; return nil }); er != nil || effects[1104] != 2000 || effects[1114] != 10 {
		t.Fatal("book type accumulation or milestone effect missing", effects, er)
	}
	// Two actual researched peers, one same-server and one foreign-server.
	// An attribute-only score account must never turn into a fake detail row.
	for i := 0; i < 3; i++ {
		peerAccount := fmt.Sprintf("%s-peer%d", account, i)
		_, er = a.Transaction(peerAccount, func() *storage.Role { return user.Initial(peerAccount) }, func(peer *storage.Role) error {
			peer.Set(gameplay.Key(2004, 6400), true)
			peer.Set(1061, gameplay.Get(role, 1061))
			if i == 1 {
				peer.Set(1061, gameplay.Get(role, 1061)+1)
			}
			if er := e.InventPrepare(peer); er != nil {
				return er
			}
			if i == 2 {
				peer.Set(gameplay.Key(11333, generated[0].Tid), int64(900000000))
				return nil
			}
			var blueprint int64
			for _, bp := range cfg.Tables["InventBlueprint"] {
				if bp.N("type") == 1 && cfg.Get("Item", bp.N("tid")).N("quality") == 2 {
					blueprint = bp.N("tid")
					break
				}
			}
			if er := e.GrantInventBlueprint(peer, gameplay.NewAward(), blueprint, 1, false); er != nil {
				return er
			}
			bp := cfg.Get("InventBlueprint", blueprint)
			for j, raw := range bp.A("research_cost_item") {
				peer.Set(gameplay.Key(13005, gameconfig.Number(raw)), gameconfig.Number(bp.A("research_cost_count")[j]))
			}
			original := cfg.Tables["Invent"]
			cfg.Tables["Invent"] = []gameconfig.Row{cfg.Get("Invent", generated[0].Tid)}
			defer func() { cfg.Tables["Invent"] = original }()
			_, er := e.InventResearch(peer, blueprint, 1, false)
			return er
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	rank := check("getRankList", map[string]any{"tid": generated[0].Tid}, true).Response.Data.(map[string]any)
	entries := rank["list"].([]any)
	if len(entries) != 2 || rank["myRank"].(map[string]any)["playerId"] != role.ID {
		t.Fatal("ranking fabricated entries", rank)
	}
	check("removeExhibit", map[string]any{"typeTid": int64(1), "slotTid": int64(1)}, true)
	check("removeExhibit", map[string]any{"typeTid": int64(1), "slotTid": int64(1)}, true)
	if p, er := e.InventPower(load(a)); er != nil || p != 0 {
		t.Fatal("removed exhibition power retained", p, er)
	}
	bestID := rank["myRank"].(map[string]any)["invent"].(gameplay.InventPublic).ID
	if _, er = a.Transaction(account, initial, func(r *storage.Role) error { _, err := e.InventDecompose(r, []int64{bestID}, ""); return err }); er != nil {
		t.Fatal(er)
	}
	rank = check("getRankList", map[string]any{"tid": generated[0].Tid}, true).Response.Data.(map[string]any)
	if rank["myRank"].(map[string]any)["invent"].(gameplay.InventPublic).ID != bestID {
		t.Fatal("real historical research achievement erased by decomposition")
	}
	reopened := open()
	defer reopened.Close()
	last := load(reopened)
	if gameplay.Get(last, gameplay.Key(7333, 101)) != 0 || gameplay.Get(last, gameplay.Key(9333, generated[0].Tid)) != 1 || gameplay.Get(last, gameplay.Key(12333, 1)) != 1 {
		t.Fatal("exhibition/book data lost on reopen")
	}
	if p := os.Getenv("SHIGUANG_INVENT_EXHIBITION_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
