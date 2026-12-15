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
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInventProductionRealSourceConcurrentRollbackAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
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
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("invent-production-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	role, err := a.Transaction(account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6400), true); return e.InventPrepare(r) })
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	reg := func(store *storage.Store) *message.Registry {
		r := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
		m.registerInventFoundation(r)
		m.registerInventProduction(r)
		return r
	}
	ra, rb := reg(a), reg(b)
	load := func(store *storage.Store) *storage.Role {
		t.Helper()
		r, err := store.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	seed := func(fn func(*storage.Role) error) {
		t.Helper()
		if _, err := a.Transaction(account, initial, fn); err != nil {
			t.Fatal(err)
		}
	}
	wires := map[string][]byte{}
	snap, err := e.InventSnapshot(role)
	if err != nil || len(snap.ProjectList) != 5 || len(snap.InventList) != 0 {
		t.Fatal("actual project bootstrap", snap, err)
	}
	wires["bootstrap"], err = msgpack.Marshal(proto.Push{Sequence: -3, OpCode: 612054, Data: snap})
	if err != nil {
		t.Fatal(err)
	}
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 40, Module: "invent", Operation: op, Data: data})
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
			if len(out.Pushes) == 0 || out.Pushes[len(out.Pushes)-1].OpCode != 612054 {
				t.Fatal("missing full inventory sync", op)
			}
			wires[op+":sync"], er = msgpack.Marshal(out.Pushes[len(out.Pushes)-1])
			if er != nil {
				t.Fatal(er)
			}
			if op == "setLock" {
				key := fmt.Sprintf("setLock:%v", data.(map[string]any)["locked"])
				wires[key] = append([]byte(nil), wires[op]...)
				wires[key+":sync"] = append([]byte(nil), wires[op+":sync"]...)
			}
		}
		return out
	}
	project := snap.ProjectList[0]
	cost := cfg.Get("InventProject", project.Tid).N("invest_cost")
	seed(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 100011), cost); return nil })
	data := map[string]any{"projectUidList": []any{project.UID}}
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	actualInvest := make(chan proto.Response, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := ra
			if i%2 != 0 {
				r = rb
			}
			out, er := call(r, "invest", data)
			results <- er == nil && out.Response.Code == nil
			if er == nil && out.Response.Code == nil {
				actualInvest <- out.Response
			}
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for ok := range results {
		if ok {
			wins++
		}
	}
	if wins != 1 || gameplay.Get(load(b), gameplay.Key(13005, 100011)) != 0 {
		t.Fatal("project investment raced", wins)
	}
	current, _ := e.InventSnapshot(load(a))
	for _, v := range current.ProjectList {
		if v.UID == project.UID {
			project = v
		}
	}
	wires["invest"], err = msgpack.Marshal(<-actualInvest)
	if err != nil {
		t.Fatal(err)
	}
	check("claimProject", map[string]any{"projectUid": project.UID}, false)
	now = time.Unix(project.EndTime+1, 0)
	before, _ := json.Marshal(load(a))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, er := e.InventClaimProject(r, project.UID); er != nil {
			return er
		}
		return errors.New("injected project grant abort")
	})
	after, _ := json.Marshal(load(b))
	if err == nil || string(before) != string(after) {
		t.Fatal("project claim rollback leaked", err)
	}
	claimed := check("claimProject", map[string]any{"projectUid": project.UID}, true)
	if len(claimed.Response.Data.(*gameplay.Award).IDs) < 2 {
		t.Fatal("project fixed prizes/blueprint absent")
	}
	check("claimProject", map[string]any{"projectUid": project.UID}, false)
	blueprint := int64(0)
	for _, bp := range cfg.Tables["InventBlueprint"] {
		if gameplay.Get(load(a), gameplay.Key(14333, bp.N("tid"))) > 0 {
			blueprint = bp.N("tid")
			break
		}
	}
	if blueprint == 0 {
		t.Fatal("project failed to grant real blueprint source")
	}
	bp := cfg.Get("InventBlueprint", blueprint)
	seed(func(r *storage.Role) error {
		for i, raw := range bp.A("research_cost_item") {
			r.Set(gameplay.Key(13005, gameconfig.Number(raw)), gameconfig.Number(bp.A("research_cost_count")[i]))
		}
		return nil
	})
	request := map[string]any{"blueprintTid": blueprint, "tradeable": false, "count": int64(1)}
	bad := map[string]any{"blueprintTid": blueprint, "tradeable": true, "count": int64(1)}
	check("research", bad, false)
	before, _ = json.Marshal(load(a))
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, er := e.InventResearch(r, blueprint, 1, false); er != nil {
			return er
		}
		return errors.New("injected research instance/debit abort")
	})
	after, _ = json.Marshal(load(b))
	if err == nil || string(before) != string(after) {
		t.Fatal("research rollback leaked", err)
	}
	researched := check("research", request, true)
	check("research", request, false)
	instance := researched.Response.Data.(map[string]any)["list"].([]any)[0].(map[string]any)["invent"].(gameplay.InventPublic)
	scores := researched.Response.Data.(map[string]any)["list"].([]any)[0].(map[string]any)["scoreL"].([]int64)
	if instance.ID <= 0 || instance.State != 1 || len(instance.PropList) < 1 || len(scores) != 5 || instance.Score < 1 || instance.Tradeable {
		t.Fatal("invalid actual generated invention", instance, scores)
	}
	check("setLock", map[string]any{"id": instance.ID, "locked": true}, true)
	decompose := map[string]any{"ids": []any{instance.ID}}
	check("decompose", decompose, false)
	check("setLock", map[string]any{"id": instance.ID, "locked": false}, true)
	pw, next := strings.Repeat("7", 6), strings.Repeat("8", 6)
	check("setPassword", map[string]any{"password": pw}, true)
	seed(func(r *storage.Role) error { return e.InventLogin(r) })
	check("decompose", decompose, false)
	check("verifyPassword", map[string]any{"password": next, "rememberLogin": false}, false)
	check("verifyPassword", map[string]any{"password": pw, "rememberLogin": true}, true)
	check("changePassword", map[string]any{"oldPassword": pw, "newPassword": next}, true)
	check("startForceReset", nil, true)
	check("cancelForceReset", nil, true)
	prior := gameplay.Get(load(a), gameplay.Key(13005, 100011))
	check("decompose", decompose, true)
	check("decompose", decompose, false)
	q := cfg.Get("Invent", instance.Tid).N("quality")
	prize := int64(0)
	for _, row := range cfg.Tables["InventDecompose"] {
		if row.N("quality") == q {
			prize = row.N("count")
		}
	}
	if gameplay.Get(load(b), gameplay.Key(13005, 100011))-prior != prize {
		t.Fatal("decomposition configured prize")
	}
	// Upgrade another actually generated project; force the configured guarantee
	// via a persisted failure counter to make this fixture deterministic.
	current, _ = e.InventSnapshot(load(a))
	upgrade := current.ProjectList[0]
	seed(func(r *storage.Role) error {
		var projects map[int64]gameplay.InventProject
		if er := json.Unmarshal(r.Data[gameplay.InventProjectsKey], &projects); er != nil {
			return er
		}
		v := projects[upgrade.UID]
		v.Tid = 10001
		v.UpgradeCount = 3
		projects[v.UID] = v
		raw, er := json.Marshal(projects)
		if er != nil {
			return er
		}
		r.Data[gameplay.InventProjectsKey] = raw
		r.Set(gameplay.Key(13005, 177008), 5)
		return nil
	})
	upgraded := check("upgradeProject", map[string]any{"projectUid": upgrade.UID}, true).Response.Data.(map[string]any)
	if upgraded["success"] != true || upgraded["newProject"].(gameplay.InventProject).UID == upgrade.UID {
		t.Fatal("project guaranteed upgrade", upgraded)
	}
	seed(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 101000), 100); return nil })
	check("expandWarehouse", nil, true)
	reopened := open()
	defer reopened.Close()
	rs := load(reopened)
	last, er := e.InventSnapshot(rs)
	if er != nil || len(last.InventList) != 0 || gameplay.Get(rs, 6333) != 55 || gameplay.Get(rs, 21333) != 1 || gameplay.Get(rs, gameplay.Key(14333, blueprint)) != 0 {
		t.Fatal("invention full source lifecycle lost on reopen", last, er)
	}
	if p := os.Getenv("SHIGUANG_INVENT_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
