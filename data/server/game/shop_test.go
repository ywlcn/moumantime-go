package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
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

func TestShopNoUseConcurrentLimitAndRollback(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if file != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("shop-night-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 110), 1)
		r.Set(gameplay.Key(13005, 101000), 10000)
		r.Set(gameplay.Key(1018, 10002), 49)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before := gameplay.Get(r, gameplay.Key(13005, 110124))
	call := func(s *storage.Store, list []any) (message.Result, error) {
		reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "shop", Operation: "batchBuyNoUse", Data: list})
	}
	entry := func(id, count int64) any { return map[string]any{"tid": id, "count": count} }
	out, err := call(a, []any{entry(10002, 1), entry(-1, 1)})
	if err != nil || out.Response.Code == nil {
		t.Fatal("invalid batch accepted", err)
	}
	loaded, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(13005, 101000)) != 10000 || gameplay.Get(loaded, gameplay.Key(1018, 10002)) != 49 {
		t.Fatal("failed batch charged")
	}
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	errs := make(chan error, 2)
	for _, s := range []*storage.Store{a, b} {
		wg.Add(1)
		go func(s *storage.Store) {
			defer wg.Done()
			out, err := call(s, []any{entry(10002, 1)})
			errs <- err
			results <- out.Response.Code == nil
		}(s)
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	success := 0
	for ok := range results {
		if ok {
			success++
		}
	}
	if success != 1 {
		t.Fatal("limit race", success)
	}
	c := open()
	defer c.Close()
	loaded, err = c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(13005, 101000)) != 9994 || gameplay.Get(loaded, gameplay.Key(13005, 110124)) != before+1 || gameplay.Get(loaded, gameplay.Key(1018, 10002)) != 50 {
		t.Fatal("purchase state mismatch")
	}
	reg := game.New(&message.Context{Store: a, Initialize: user.Initial, Engine: e}).Registry
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	for _, op := range []string{"buy", "batchBuy"} {
		var data any = entry(10005, 1)
		if op == "batchBuy" {
			data = []any{data}
		}
		out, err := reg.Dispatch(session, proto.Request{Sequence: 2, Module: "shop", Operation: op, Data: data})
		if err != nil || out.Response.Code != nil {
			t.Fatal("ordinary shop purchase", op, err, out.Response.Code)
		}
		var award *gameplay.Award
		if op == "buy" {
			award = out.Response.Data.(*gameplay.Award)
		} else {
			award = out.Response.Data.([]*gameplay.Award)[0]
		}
		if len(award.IDs) != 1 || award.IDs[0] != gameplay.Key(13005, 110119) || award.Counts[0] != 1 {
			t.Fatal("ordinary purchase consumed inventory item", award)
		}
	}
	loaded, err = a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(13005, 110119)) != 2 || gameplay.Get(loaded, gameplay.Key(1018, 10005)) != 2 {
		t.Fatal("ordinary inventory purchase state mismatch")
	}
	// The real UI uses shop.buy for speed cards. Two handles race its last slot.
	speedLimit, err := e.CurveValue(cfg.Get("Shop", 10004).N("buy_stage_type"), gameplay.Get(loaded, 5001))
	if err != nil || speedLimit < 1 {
		t.Fatal("speed limit fixture", err)
	}
	beforeSpeed := gameplay.Get(loaded, gameplay.Key(13005, 110008))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(1018, 10004), speedLimit-1)
		r.Set(gameplay.Key(13005, 101000), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	speedResults := make(chan bool, 2)
	speedErrors := make(chan error, 2)
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func(store *storage.Store) {
			defer wg.Done()
			reg := game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: e}).Registry
			out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 4, Module: "shop", Operation: "buy", Data: entry(10004, 1)})
			speedErrors <- err
			speedResults <- out.Response.Code == nil
		}(store)
	}
	wg.Wait()
	close(speedResults)
	close(speedErrors)
	for err := range speedErrors {
		if err != nil {
			t.Fatal(err)
		}
	}
	speedSuccess := 0
	for ok := range speedResults {
		if ok {
			speedSuccess++
		}
	}
	loaded, err = c.LoadOrCreate(account, initial)
	if err != nil || speedSuccess != 1 || gameplay.Get(loaded, gameplay.Key(13005, 110008)) != beforeSpeed+1 || gameplay.Get(loaded, gameplay.Key(13005, 101000)) != 995 || gameplay.Get(loaded, gameplay.Key(1018, 10004)) != speedLimit {
		t.Fatal("speed card purchase race", speedSuccess, err)
	}
	// Batch factory completion shares the same authoritative transaction boundary.
	row := e.BuildLevel(401, 20)
	limit := row.N("factory_lv_limit")
	factory := e.Factory(401).N("tid")
	if limit <= 0 || limit > 1000 {
		t.Fatal("factory fixture limit")
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(3020, 401), 1)
		r.Set(gameplay.Key(2020, 401), 20)
		r.Set(gameplay.Key(27020, factory), 0)
		for _, item := range row.A("factory_cost_item") {
			r.Set(gameplay.Key(13005, gameconfig.Number(item)), 1000000000)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	factoryErrors := make(chan error, 2)
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func(store *storage.Store) {
			defer wg.Done()
			reg := game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: e}).Registry
			out, er := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 3, Module: "build", Operation: "childAllLevelUp", Data: map[string]any{"buildTid": int64(401)}})
			if er == nil && out.Response.Code != nil {
				er = fmt.Errorf("factory batch refused: %v", out.Response.Code)
			}
			factoryErrors <- er
		}(store)
	}
	wg.Wait()
	close(factoryErrors)
	for er := range factoryErrors {
		if er != nil {
			t.Fatal(er)
		}
	}
	loaded, err = c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(27020, factory)) != limit {
		t.Fatal("factory did not reach cap")
	}
	for i, item := range row.A("factory_cost_item") {
		want := int64(1000000000) - gameconfig.Number(row.A("factory_cost_count")[i])*limit
		if gameplay.Get(loaded, gameplay.Key(13005, gameconfig.Number(item))) != want {
			t.Fatal("factory charged twice")
		}
	}
}
