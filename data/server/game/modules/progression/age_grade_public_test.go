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

func TestAgeGradePublicProtocolsDurableAndConcurrent(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Tables["UnionEvaluate"]) == 0 || len(cfg.Tables["InventType"]) == 0 {
		t.Fatal("grade/invention tables not loaded")
	}
	e := &gameplay.Engine{Config: cfg}
	nonce := time.Now().UnixNano()
	server := int64(1000000) + nonce%100000000
	ageWorld := fmt.Sprintf("\x00test/age-ranks-%d", nonce)
	gradeWorld := fmt.Sprintf("\x00test/grade-%d", nonce)
	sessions := []*message.Session{}
	for i := 0; i < 12; i++ {
		account := fmt.Sprintf("age-grade-%d-%d", nonce, i)
		r, er := a.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.Set(1061, server)
			r.Set(gameplay.Key(2007, 2), true)
			r.Set(gameplay.Key(6007, 2), e.Sec()-100+int64(i))
			r.Set(49001, int64(1))
			if i == 0 {
				r.Set(49001, int64(4))
			}
			if i == 11 {
				r.Set(1061, server+1)
			}
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	initWorld := func() *storage.Role { r := unionInitial(); r.Account = gradeWorld; return r }
	g := &gameplay.UnionData{ID: 777, Level: 1, Leader: sessions[0].RoleID, Members: map[int64]gameplay.UnionMember{}, Applications: map[int64]gameplay.UnionMember{}}
	for i := 0; i < 2; i++ {
		job := int64(4)
		if i == 0 {
			job = 1
		}
		g.Members[sessions[i].RoleID] = gameplay.UnionMember{ID: sessions[i].RoleID, Account: sessions[i].Account, Job: job}
	}
	data, _ := json.Marshal(gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{g.ID: g}})
	if _, err = a.Transaction(gradeWorld, initWorld, func(r *storage.Role) error { r.Data = map[string]json.RawMessage{"unions": data}; return nil }); err != nil {
		t.Fatal(err)
	}
	reg := func(store *storage.Store) *message.Registry {
		r := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
		m.registerAgeRankWorld(r, ageWorld)
		m.registerGradesWorld(r, gradeWorld)
		m.registerOtherInvent(r)
		return r
	}
	ra, rb := reg(a), reg(b)
	wires := map[string][]byte{}
	call := func(reg *message.Registry, i int, mod, op string, data any) (message.Result, error) {
		return reg.Dispatch(sessions[i], proto.Request{Sequence: 38, Module: mod, Operation: op, Data: data})
	}
	check := func(i int, mod, op string, data any, success bool) message.Result {
		t.Helper()
		out, er := call(ra, i, mod, op, data)
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatal(i, mod, op, out.Response.Code, er)
		}
		if success {
			wire, er := msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
			wires[mod+"."+op] = wire
		}
		return out
	}
	age := map[string]any{"tid": int64(2)}
	list := check(0, "leader", "getAgeRankList", age, true).Response.Data.([]gameplay.AgeArrival)
	if len(list) != 10 || list[0].RoleID != sessions[0].RoleID {
		t.Fatal("age list mixed servers or lost arrival order", list)
	}
	check(10, "leader", "getAgeRankLimitAward", age, false)
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := ra
			if i%2 != 0 {
				r = rb
			}
			out, er := call(r, 0, "leader", "getAgeRankLimitAward", age)
			ok := er == nil && out.Response.Code == nil
			if ok {
				award := out.Response.Data.(*gameplay.Award)
				ok = len(award.IDs) > 0
			}
			results <- ok
		}(i)
	}
	wg.Wait()
	close(results)
	grants := 0
	for ok := range results {
		if ok {
			grants++
		}
	}
	if grants != 1 {
		t.Fatal("limited age prize duplicated", grants)
	}
	check(0, "leader", "getAgeRankLimitAward", age, true)
	check(1, "leader", "getAgeRankAward", age, true)
	check(1, "leader", "getAgeRankAward", age, true)
	// A role below the age may claim the first-arrival celebration reward,
	// as the original UI checks only the actual server first-arrival marker.
	if _, err = a.Transaction(sessions[2].Account, func() *storage.Role { return user.Initial(sessions[2].Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2007, 2), false); return nil }); err != nil {
		t.Fatal(err)
	}
	check(2, "leader", "getAgeRankAward", age, true)
	check(0, "leader", "getAgeRankAward", map[string]any{"tid": int64(3)}, false)
	rank := check(0, "grade", "rank", nil, true).Response.Data.(map[string]any)
	if rank["myGrade"].(int64) != 4 || rank["myRank"].(int64) != 1 || len(rank["rankList"].([]any)) != 11 {
		t.Fatal("grade rank synthetic or cross-server", rank)
	}
	quotas := func(a, b int64) map[string]any {
		return map[string]any{"setting": []any{map[string]any{"grade": int64(1), "count": a}, map[string]any{"grade": int64(2), "count": int64(0)}, map[string]any{"grade": int64(3), "count": int64(0)}, map[string]any{"grade": int64(4), "count": b}}}
	}
	check(1, "grade", "setting", quotas(-1, 1), false)
	check(0, "grade", "setting", quotas(0, 1), false)
	check(0, "grade", "setting", quotas(1, -1), false)
	check(0, "grade", "setting", quotas(-1, 1), true)
	check(0, "grade", "setting", quotas(-1, 1), true)
	load := func(store *storage.Store, index int) *storage.Role {
		t.Helper()
		r, er := store.LoadOrCreate(sessions[index].Account, func() *storage.Role { return user.Initial(sessions[index].Account) })
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	if gameplay.Get(load(b, 1), gameplay.Key(38052, 4)) != 2 || gameplay.Get(load(a, 0), gameplay.Key(37052, 4)) != 1 {
		t.Fatal("quota not projected to actual union members")
	}
	// A valid read of an empty exhibition has configured slots and real unlocks.
	profile := map[string]any{"roleId": sessions[0].RoleID, "serverId": server}
	out := check(1, "other", "getOtherInventInfo", profile, true).Response.Data.(map[string]any)
	if len(out["slotList"].([]any)) != len(cfg.Tables["InventType"])*len(cfg.Tables["InventSlot"]) {
		t.Fatal("invention slot layout lost")
	}
	instance := gameplay.InventPublic{ID: 12345, Tid: 1, State: 2, TypeTid: 1, SlotTid: 1, PropList: []gameplay.InventProp{{Prop: 10011, Value: 400}}}
	records, _ := json.Marshal(map[int64]gameplay.InventPublic{12345: instance})
	if _, err = a.Transaction(sessions[0].Account, func() *storage.Role { return user.Initial(sessions[0].Account) }, func(r *storage.Role) error {
		if r.Data == nil {
			r.Data = map[string]json.RawMessage{}
		}
		r.Data[gameplay.InventRecordsKey] = records
		r.Set(gameplay.Key(8333, 1), true)
		r.Set(gameplay.Key(7333, 101), 12345)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	public := check(1, "other", "getOtherInventInfo", profile, true).Response.Data.(map[string]any)["slotList"].([]any)[0].(map[string]any)["invent"].(gameplay.InventPublic)
	if public.ID != 12345 || public.Power != 144000 {
		t.Fatal("actual invention not projected", public)
	}
	check(1, "other", "getOtherInventInfo", map[string]any{"roleId": sessions[0].RoleID, "serverId": server + 10}, false)
	// Abort after a reward and claim flag were prepared: neither may publish.
	actorBefore, _ := json.Marshal(load(a, 3))
	all, _ := a.RankingRoles()
	_, err = a.TransactionMany(map[string]func() *storage.Role{ageWorld: func() *storage.Role { return ageRankInitial(ageWorld) }, sessions[3].Account: func() *storage.Role { return user.Initial(sessions[3].Account) }}, func(roles map[string]*storage.Role) error {
		if _, er := e.AgeRankCommand(roles[ageWorld], roles[sessions[3].Account], all, 2, "getAgeRankAward"); er != nil {
			return er
		}
		return errors.New("injected age prize commit failure")
	})
	actorAfter, _ := json.Marshal(load(b, 3))
	if err == nil || string(actorBefore) != string(actorAfter) {
		t.Fatal("age claim rollback leaked", err)
	}
	reopened := open()
	defer reopened.Close()
	r := load(reopened, 0)
	if gameplay.Get(r, gameplay.Key(13005, 119101)) != 1 || gameplay.Get(r, gameplay.Key(38052, 4)) != 2 || gameplay.Get(r, gameplay.Key(7333, 101)) != 12345 {
		t.Fatal("reopen lost rank prize/quota/invent data")
	}
	if p := os.Getenv("SHIGUANG_AGE_GRADE_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
