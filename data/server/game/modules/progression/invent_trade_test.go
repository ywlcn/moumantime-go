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

func TestInventTradeRealPartiesConcurrentAtomicRollbackAndReopen(t *testing.T) {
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
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	prefix := fmt.Sprintf("invent-trade-%d", time.Now().UnixNano())
	world := "\x00" + prefix
	server := int64(now.UnixNano()%100000000 + 500000000)
	accounts := []string{prefix + "-seller"}
	for i := 0; i < 12; i++ {
		accounts = append(accounts, fmt.Sprintf("%s-buyer%d", prefix, i))
	}
	initial := func(account string) func() *storage.Role {
		return func() *storage.Role { return user.Initial(account) }
	}
	sessions := map[string]*message.Session{}
	for i, account := range accounts {
		role, er := a.Transaction(account, initial(account), func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 6400), true)
			r.Set(1061, server)
			if i > 0 {
				r.Set(gameplay.Key(13005, 177006), int64(10000))
			}
			return e.InventPrepare(r)
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions[account] = &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	}
	seller := accounts[0]
	var inventions []gameplay.InventPublic
	_, err = a.Transaction(seller, initial(seller), func(r *storage.Role) error {
		var blueprint int64
		for _, row := range cfg.Tables["InventBlueprint"] {
			if row.N("type") == 1 && cfg.Get("Item", row.N("tid")).N("quality") == 3 {
				blueprint = row.N("tid")
				break
			}
		}
		// Only this isolated fixture grants trusted tradeable-blueprint ownership.
		// The protocol can never promote an ordinary blueprint to tradeable.
		if er := e.GrantInventBlueprint(r, gameplay.NewAward(), blueprint, 4, true); er != nil {
			return er
		}
		bp := cfg.Get("InventBlueprint", blueprint)
		for i, raw := range bp.A("research_cost_item") {
			r.Set(gameplay.Key(13005, gameconfig.Number(raw)), 4*gameconfig.Number(bp.A("research_cost_count")[i]))
		}
		q := cfg.Get("InventBlueprintQuality", 3)
		weights := q["invent_quality_weight"]
		definitions := cfg.Tables["Invent"]
		defer func() { q["invent_quality_weight"] = weights; cfg.Tables["Invent"] = definitions }()
		for i := 0; i < 4; i++ {
			quality := int64(4)
			if i == 3 {
				quality = 5
			}
			q["invent_quality_weight"] = []any{int64(0), int64(0), int64(0), int64(0), int64(0)}
			q.A("invent_quality_weight")[quality-2] = int64(100)
			var def gameconfig.Row
			for _, row := range definitions {
				if row.N("type") == 1 && row.N("quality") == quality {
					def = row
					break
				}
			}
			cfg.Tables["Invent"] = []gameconfig.Row{def}
			out, er := e.InventResearch(r, blueprint, 1, true)
			if er != nil {
				return er
			}
			inventions = append(inventions, out.(map[string]any)["list"].([]any)[0].(map[string]any)["invent"].(gameplay.InventPublic))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: a, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerInventTradeWorld(reg, world)
	ctxB := &message.Context{Store: b, Engine: e, Initialize: user.Initial}
	regB := message.NewRegistry()
	(&Module{Context: ctxB}).registerInventTradeWorld(regB, world)
	wires := map[string][]byte{}
	initialSeller, er := a.LoadOrCreate(seller, initial(seller))
	if er != nil {
		t.Fatal(er)
	}
	bootstrap, er := e.InventSnapshot(initialSeller)
	if er != nil {
		t.Fatal(er)
	}
	wires["bootstrap"], er = msgpack.Marshal(proto.Push{Sequence: -3, OpCode: 612054, Data: bootstrap})
	if er != nil {
		t.Fatal(er)
	}
	call := func(r *message.Registry, account, op string, data any) (message.Result, error) {
		return r.Dispatch(sessions[account], proto.Request{Sequence: 42, Module: "invent", Operation: op, Data: data})
	}
	check := func(account, op string, data any, success bool) message.Result {
		t.Helper()
		out, er := call(reg, account, op, data)
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, er)
		}
		if success {
			wires[op], er = msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
			for _, p := range out.Pushes {
				wires[op+fmt.Sprintf(":push%d", p.OpCode)], er = msgpack.Marshal(p)
				if er != nil {
					t.Fatal(er)
				}
			}
			if _, exists := wires["first:"+op]; !exists {
				wires["first:"+op] = append([]byte(nil), wires[op]...)
				for _, p := range out.Pushes {
					key := fmt.Sprintf("%s:push%d", op, p.OpCode)
					wires["first:"+key] = append([]byte(nil), wires[key]...)
				}
			}
		}
		return out
	}
	load := func(account string) *storage.Role {
		t.Helper()
		r, er := a.LoadOrCreate(account, initial(account))
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	balance := func(account string) int64 { return gameplay.Get(load(account), gameplay.Key(13005, 177006)) }
	put := func(id, price int64, anonymous bool) any {
		return map[string]any{"inventId": id, "price": price, "durationHour": int64(604800), "anonymous": anonymous}
	}
	id := inventions[0].ID
	check(accounts[1], "putOnSale", put(id, 500, false), false)
	check(seller, "putOnSale", put(id, 1, false), false)
	check(seller, "putOnSale", map[string]any{"inventId": id, "price": int64(500), "durationHour": int64(1), "anonymous": false}, false)
	if _, er := a.Transaction(seller, initial(seller), func(r *storage.Role) error { return e.InventSetLock(r, id, true) }); er != nil {
		t.Fatal(er)
	}
	check(seller, "putOnSale", put(id, 500, false), false)
	if _, er := a.Transaction(seller, initial(seller), func(r *storage.Role) error { return e.InventSetLock(r, id, false) }); er != nil {
		t.Fatal(er)
	}
	check(seller, "putOnSale", put(id, 500, false), true)
	check(seller, "putOnSale", put(id, 500, false), true)
	if gameplay.Get(load(seller), 5333) != 1 {
		t.Fatal("idempotent listing consumed weekly count twice")
	}
	mine := check(seller, "getMyTradeList", nil, true).Response.Data.(map[string]any)["list"].([]gameplay.InventListing)
	if len(mine) != 1 || mine[0].Invent.State != 3 {
		t.Fatal("real seller listing missing")
	}
	buyer := accounts[1]
	check(buyer, "toggleFavorite", map[string]any{"inventId": id, "favorited": true}, true)
	check(buyer, "toggleFavorite", map[string]any{"inventId": id, "favorited": true}, true)
	list := check(buyer, "getTradeList", map[string]any{"page": int64(1), "favorite": true}, true).Response.Data.(map[string]any)["list"].([]gameplay.InventListing)
	if len(list) != 1 || list[0].CollectNum != 1 {
		t.Fatal("favorite double counted", list)
	}
	check(seller, "updateListingPrice", map[string]any{"inventId": id, "price": int64(600), "anonymous": true}, true)
	priceChanged := check(buyer, "buy", map[string]any{"inventId": id, "price": int64(500)}, true)
	if priceChanged.Response.Data.(gameplay.InventListing).Price != 600 || priceChanged.Response.Data.(gameplay.InventListing).SellerID != 0 || balance(buyer) != 10000 || len(priceChanged.Pushes) != 1 {
		t.Fatal("stale quote charged or delivered")
	}
	if _, er := a.Transaction(buyer, initial(buyer), func(r *storage.Role) error { r.Set(gameplay.Key(13005, 177006), int64(0)); return nil }); er != nil {
		t.Fatal(er)
	}
	check(buyer, "buy", map[string]any{"inventId": id, "price": int64(600)}, false)
	if _, er := a.Transaction(buyer, initial(buyer), func(r *storage.Role) error { r.Set(gameplay.Key(13005, 177006), int64(10000)); return nil }); er != nil {
		t.Fatal(er)
	}
	check(seller, "buy", map[string]any{"inventId": id, "price": int64(600)}, false)
	foreign := accounts[12]
	if _, er := a.Transaction(foreign, initial(foreign), func(r *storage.Role) error { r.Set(1061, server+1); return nil }); er != nil {
		t.Fatal(er)
	}
	check(foreign, "buy", map[string]any{"inventId": id, "price": int64(600)}, false)
	var wg sync.WaitGroup
	results := make(chan struct {
		account string
		out     message.Result
		err     error
	}, 11)
	for i := 1; i < 12; i++ {
		account := accounts[i]
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := reg
			if i%2 != 0 {
				r = regB
			}
			out, er := call(r, account, "buy", map[string]any{"inventId": id, "price": int64(600)})
			results <- struct {
				account string
				out     message.Result
				err     error
			}{account, out, er}
		}(i)
	}
	wg.Wait()
	close(results)
	winner := ""
	wins := 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.out.Response.Code == nil {
			wins++
			winner = result.account
			wires["buy"], err = msgpack.Marshal(result.out.Response)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range result.out.Pushes {
				wires[fmt.Sprintf("buy:push%d", p.OpCode)], err = msgpack.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
			}
			wires["buy:committed"] = append([]byte(nil), wires["buy"]...)
			wires["buy:committed:sync"] = append([]byte(nil), wires["buy:push612054"]...)
			wires["buy:committed:result"] = append([]byte(nil), wires["buy:push612052"]...)
		}
	}
	if wins != 1 || balance(seller) != 540 || balance(winner) != 9400 {
		t.Fatal("concurrent buy did not atomically debit/credit/transfer", wins, balance(seller), balance(winner))
	}
	// Two seller windows independently drain the same committed delivery event.
	for window := 0; window < 2; window++ {
		count := 0
		for _, c := range []*message.Context{ctx, ctxB} {
			session := &message.Session{Account: seller, RoleID: sessions[seller].RoleID, Authenticated: true}
			for _, p := range c.Drain(session) {
				if p.OpCode == 612051 {
					count++
					wires["seller:onSold"], err = msgpack.Marshal(p)
					if err != nil {
						t.Fatal(err)
					}
				}
				if p.OpCode == 612054 {
					wires["seller:sync"], err = msgpack.Marshal(p)
					if err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		if count != 1 {
			t.Fatal("seller notification lost or duplicated between windows", window, count)
		}
	}
	again := check(winner, "buy", map[string]any{"inventId": id, "price": int64(600)}, true)
	if len(again.Pushes) != 1 || balance(winner) != 9400 || balance(seller) != 540 {
		t.Fatal("buy retry duplicated grant or paid twice")
	}
	if len(check(seller, "getMyTradeList", nil, true).Response.Data.(map[string]any)["list"].([]gameplay.InventListing)) != 0 {
		t.Fatal("sold listing remained")
	}
	bought := check(winner, "getTradeRecord", map[string]any{"isBuy": true}, true).Response.Data.(map[string]any)["list"].([]gameplay.InventTradeRecord)
	if len(bought) != 1 || bought[0].Price != 600 || bought[0].PartnerID != 0 || bought[0].Invent.ID != id {
		t.Fatal("real buy record or anonymous partner wrong", bought)
	}
	check(seller, "getTradeRecord", map[string]any{"isBuy": false}, true)
	check(winner, "putOnSale", put(id, 600, false), false)
	// Three-party rollback after all real asset and instance writes.
	second := inventions[1].ID
	check(seller, "putOnSale", put(second, 500, false), true)
	initWorld := func() *storage.Role { r := inventMarketInitial(); r.Account = world; return r }
	initMany := map[string]func() *storage.Role{world: initWorld, seller: initial(seller), buyer: initial(buyer)}
	before := map[string]string{}
	for key, init := range initMany {
		r, er := a.LoadOrCreate(key, init)
		if er != nil {
			t.Fatal(er)
		}
		raw, _ := json.Marshal(r)
		before[key] = string(raw)
	}
	_, err = a.TransactionMany(initMany, func(roles map[string]*storage.Role) error {
		if _, er := e.InventTrade(roles[world], roles[buyer], roles, "buy", gameplay.InventTradeRequest{InventID: second, Price: 500}); er != nil {
			return er
		}
		return errors.New("injected seller credit and buyer delivery abort")
	})
	if err == nil {
		t.Fatal("injected transaction unexpectedly committed")
	}
	for key, init := range initMany {
		r, er := b.LoadOrCreate(key, init)
		if er != nil {
			t.Fatal(er)
		}
		raw, _ := json.Marshal(r)
		if string(raw) != before[key] {
			t.Fatal("trade rollback leaked", key)
		}
	}
	if _, er := a.Transaction(seller, initial(seller), func(r *storage.Role) error { r.Set(gameplay.Key(13005, 177006), int64(9007199254740991)); return nil }); er != nil {
		t.Fatal(er)
	}
	buyerBefore := balance(buyer)
	check(buyer, "buy", map[string]any{"inventId": second, "price": int64(500)}, false)
	if balance(buyer) != buyerBefore {
		t.Fatal("overflow refusal spent buyer funds")
	}
	if _, er := a.Transaction(seller, initial(seller), func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 177006), int64(540))
		return e.InventPassword(r, "setPassword", "712643", "", false)
	}); er != nil {
		t.Fatal(er)
	}
	if _, er := a.Transaction(seller, initial(seller), func(r *storage.Role) error { return e.InventLogin(r) }); er != nil {
		t.Fatal(er)
	}
	check(seller, "delist", map[string]any{"inventId": second, "password": "123123"}, false)
	check(seller, "delist", map[string]any{"inventId": second, "password": "712643"}, true)
	check(seller, "delist", map[string]any{"inventId": second, "password": "712643"}, true)
	third := inventions[2].ID
	if _, er := a.Transaction(seller, initial(seller), func(r *storage.Role) error { r.Set(5333, int64(5)); return nil }); er != nil {
		t.Fatal(er)
	}
	check(seller, "putOnSale", map[string]any{"inventId": third, "price": int64(500), "durationHour": int64(604800), "anonymous": false, "password": "712643"}, false)
	if _, er := a.Transaction(seller, initial(seller), func(r *storage.Role) error { r.Set(5333, int64(2)); return nil }); er != nil {
		t.Fatal(er)
	}
	check(seller, "putOnSale", map[string]any{"inventId": third, "price": int64(500), "durationHour": int64(604800), "anonymous": false, "password": "712643"}, true)
	high := inventions[3].ID
	check(seller, "putOnSale", map[string]any{"inventId": high, "price": int64(800), "durationHour": int64(604800), "anonymous": false, "password": "712643"}, true)
	check(buyer, "buy", map[string]any{"inventId": high, "price": int64(800)}, false)
	now = now.Add(2*time.Hour + time.Second)
	check(buyer, "buy", map[string]any{"inventId": high, "price": int64(800)}, true)
	now = now.Add(7 * 24 * time.Hour)
	check(seller, "getMyTradeList", nil, true)
	snap, er := e.InventSnapshot(load(seller))
	if er != nil {
		t.Fatal(er)
	}
	for _, v := range snap.InventList {
		if v.ID == third && (v.State != 1 || v.ListingSaleEndTime != 0) {
			t.Fatal("expired listing did not return real instance")
		}
	}
	reopened := open()
	defer reopened.Close()
	r, er := reopened.LoadOrCreate(winner, initial(winner))
	if er != nil {
		t.Fatal(er)
	}
	snap, er = e.InventSnapshot(r)
	if er != nil {
		t.Fatal(er)
	}
	found := false
	for _, v := range snap.InventList {
		if v.ID == id {
			found = true
			if v.State != 1 || v.TradeCooldownEnd <= 0 {
				t.Fatal("purchased instance state lost")
			}
		}
	}
	if !found {
		t.Fatal("purchased real instance lost on reopen")
	}
	if p := os.Getenv("SHIGUANG_INVENT_TRADE_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
