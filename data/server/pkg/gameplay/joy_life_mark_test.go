package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestJoyLifeMarkActualOfficers(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, er = storage.OpenConfig(c)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	prefix := fmt.Sprintf("joy-office-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 4; i++ {
		n := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, n)
		id := base + 4*i
		if i == 3 {
			id++
		}
		makers[n] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: n, Attributes: map[string]any{"1061": int64(1), "7001": "治理修士"}}
			r.Set(Key(2004, 5150), true)
			r.Set(Key(2004, 116), true)
			r.Set(5015, 1)
			r.Set(Key(13005, 101000), 10000)
			return r
		}
	}
	var guild int64
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			r := rs[n]
			if _, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeMountCommand(rs[world], r, rs, "enterSectMount", gameconfig.Row{"activityId": int64(814)}); er != nil {
				return er
			}
		}
		var flag int64
		for _, r := range cfg.Tables["UnionFlag"] {
			if r.N("limit_lv") == 0 && r.N("item") == 0 {
				flag = r.N("tid")
				break
			}
		}
		if _, er := e.UnionCommand(rs[world], rs, rs[names[0]], "create", map[string]any{"name": "山峰验证", "declare": "真实阵营联盟", "flag": flag, "randAdd": true}); er != nil {
			return er
		}
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		guild = u.ForRole(base).ID
		if _, er = e.UnionCommand(rs[world], rs, rs[names[1]], "askJoin", map[string]any{"unionId": guild}); er != nil {
			return er
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, n, op string, target int64) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, _, _, x = e.JoyLifeGovernanceCommand(rs[world], rs[n], rs, op, gameconfig.Row{"activityId": int64(814), "minorUserId": target, "placeId": target})
			return x
		})
		return out, er
	}
	out, err := call(a, names[0], "getCampServer", 0)
	if err != nil {
		t.Fatal(err)
	}
	camp := base%4 + 1
	rows := out.(map[string]any)["camp"].([]any)
	if len(rows) != 4 {
		t.Fatal(out)
	}
	list := rows[camp-1].(map[string]any)["campUnionTempList"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["unionId"] != guild {
		t.Fatal("not actual distinct guild", out)
	}
	out, err = call(a, names[0], "getCampUserList", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["user"].([]any)) != 3 {
		t.Fatal("cross faction members", out)
	}
	if _, err = call(a, names[1], "appointMinorUser", base+8); !IsRefusal(err) {
		t.Fatal("nonleader appointed", err)
	}
	if _, err = call(a, names[0], "appointMinorUser", base+13); !IsRefusal(err) {
		t.Fatal("cross faction appointed", err)
	}
	before, _ := a.LoadOrCreate(world, makers[world])
	beforeJSON, _ := json.Marshal(before)
	abort := errors.New("office rollback")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, _, _, er := e.JoyLifeGovernanceCommand(rs[world], rs[names[0]], rs, "appointMinorUser", gameconfig.Row{"activityId": int64(814), "minorUserId": base + 4}); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	after, _ := a.LoadOrCreate(world, makers[world])
	afterJSON, _ := json.Marshal(after)
	if string(beforeJSON) != string(afterJSON) {
		t.Fatal("rollback leaked")
	}
	errorsCh := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			_, er := call(s, names[0], "appointMinorUser", base+4)
			errorsCh <- er
		}(i)
	}
	wins := 0
	for i := 0; i < 12; i++ {
		er := <-errorsCh
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate office mutations", wins)
	}
	if _, err = call(a, names[0], "appointMinorUser", 0); !IsRefusal(err) {
		t.Fatal("cooldown bypass", err)
	}
	c := open()
	defer c.Close()
	out, err = call(c, names[1], "getCampUserList", 0)
	if err != nil {
		t.Fatal(err)
	}
	office := out.(map[string]any)["camp"].(map[string]any)
	if office["minorUser"].(map[string]any)["userId"] != base+4 {
		t.Fatal("office lost on reopen", office)
	}
	// Local faction offices depend on the persisted faction, not current guild membership.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[names[1]]
		if _, er := e.UnionCommand(rs[world], rs, r, "leave", nil); er != nil {
			return er
		}
		v, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
		if er != nil {
			return er
		}
		if gameconfig.Number(v.(map[string]any)["userData"].(map[string]any)["lockUnionId"]) != 0 {
			return errors.New("left guild still displayed")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	still, err := call(a, names[1], "getCampUserList", 0)
	if err != nil {
		t.Fatal(err)
	}
	if still.(map[string]any)["camp"].(map[string]any)["minorUser"].(map[string]any)["userId"] != base+4 {
		t.Fatal("guild exit changed faction office")
	}
	now = now.Add(time.Duration(cfg.Constants.N("UNION_LEAVE_CD")) * time.Second)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[names[1]]
		var flag int64
		for _, row := range cfg.Tables["UnionFlag"] {
			if row.N("limit_lv") == 0 && row.N("item") == 0 {
				flag = row.N("tid")
				break
			}
		}
		if _, er := e.UnionCommand(rs[world], rs, r, "create", map[string]any{"name": "换盟验证", "declare": "真实换盟", "flag": flag, "randAdd": true}); er != nil {
			return er
		}
		v, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
		if er != nil {
			return er
		}
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		if gameconfig.Number(v.(map[string]any)["userData"].(map[string]any)["lockUnionId"]) != u.ForRole(r.ID).ID {
			return errors.New("new guild not displayed")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err = call(a, names[1], "getCampServer", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["camp"].([]any)[camp-1].(map[string]any)["campUnionTempList"].([]any)) != 2 {
		t.Fatal("current guild distribution stale", out)
	}
	now = now.Add(time.Minute)
	if _, err = call(a, names[0], "appointMinorUser", 0); err != nil {
		t.Fatal(err)
	}
	w, _ := a.LoadOrCreate(world, makers[world])
	push := &JoyLifeGovernancePush{Engine: e, World: world, Server: 1, Camp: camp}
	code, body, err := push.Refresh(w)
	if err != nil || code != 214181 || body.(map[string]any)["camp"].(map[string]any)["minorUser"] != nil {
		t.Fatal("stale deputy push", code, body, err)
	}
	now = now.Add(time.Minute)
	if _, err = call(a, names[0], "appointMinorUser", base+4); err != nil {
		t.Fatal(err)
	}
	// Real forging raises another member above the old leader, invalidating its authority.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[names[2]]
		if _, er := e.JoyLifeEnergyUse(r, 814, 30); er != nil {
			return er
		}
		out, er := e.JoyLifeEquipmentCommand(r, "tripodDraw", 814, 0)
		if er != nil {
			return er
		}
		eq := out.(map[string]any)["equipment"].(*JoyLifeEquipment)
		_, er = e.JoyLifeEquipmentCommand(r, "equipmentReplace", 814, eq.EquipmentID)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	out, err = call(a, names[2], "getCampUserList", 0)
	if err != nil {
		t.Fatal(err)
	}
	office = out.(map[string]any)["camp"].(map[string]any)
	if office["majorUser"].(map[string]any)["userId"] != base+8 || office["minorUser"] != nil {
		t.Fatal("leadership transition", office)
	}
	if _, err = call(a, names[0], "appointMinorUser", base+4); !IsRefusal(err) {
		t.Fatal("former leader retained authority", err)
	}
	if _, err = call(a, names[0], "markPlace", 5); !IsRefusal(err) {
		t.Fatal("old leader mark", err)
	}
	if _, err = call(a, names[2], "markPlace", 4); !IsRefusal(err) {
		t.Fatal("birthplace mark", err)
	}
	if _, err = call(a, names[2], "markPlace", 5); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[2], "markPlace", 5); err != nil {
		t.Fatal("idempotent same mark", err)
	}
	if _, err = call(a, names[2], "appointMinorUser", base+4); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[1], "markPlace", 5); !IsRefusal(err) {
		t.Fatal("duplicate officer target", err)
	}
	if _, err = call(a, names[1], "markPlace", 6); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[2], "markPlace", 7); !IsRefusal(err) {
		t.Fatal("marker cooldown", err)
	}
	now = now.Add(time.Minute)
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				st = b
			}
			_, er := call(st, names[2], "markPlace", int64(i+7))
			results <- er
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for er := range results {
		if er == nil {
			success++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if success != 1 {
		t.Fatal("concurrent marks", success)
	}
	markStore := open()
	defer markStore.Close()
	out, err = call(markStore, names[2], "getCampUserList", 0)
	if err != nil {
		t.Fatal(err)
	}
	marked := out.(map[string]any)["camp"].(map[string]any)
	if gameconfig.Number(marked["majorPlaceId"]) < 7 || gameconfig.Number(marked["minorPlaceId"]) != 6 {
		t.Fatal("lost markers", marked)
	}
	now = now.Add(time.Minute)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, _, er := e.JoyLifeGovernanceCommand(rs[world], rs[names[2]], rs, "markPlace", gameconfig.Row{"activityId": 814, "placeId": 5})
		if er != nil {
			return er
		}
		return errors.New("abort mark")
	})
	if err == nil {
		t.Fatal("rollback succeeded")
	}
	out, err = call(markStore, names[2], "getCampUserList", 0)
	if err != nil || gameconfig.Number(out.(map[string]any)["camp"].(map[string]any)["majorPlaceId"]) != gameconfig.Number(marked["majorPlaceId"]) {
		t.Fatal("rollback leaked", err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = call(a, names[2], "getCampUserList", 0); !IsRefusal(err) {
		t.Fatal("old period office accepted", err)
	}
}
