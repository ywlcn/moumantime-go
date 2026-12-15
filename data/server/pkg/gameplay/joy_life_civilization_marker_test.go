package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifeCivilMarkerActualOffices(t *testing.T) {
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
			if _, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeCivilMountCommand(rs[world], r, rs, "enterSectMount", gameconfig.Row{"activityId": int64(816)}); er != nil {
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
		v, er := e.JoyLifeCivilizationCommand(rs[names[1]], "getUserDataForEnterActivity", 816)
		if er != nil {
			return er
		}
		if gameconfig.Number(v.(map[string]any)["userData"].(map[string]any)["lockUnionId"]) != guild {
			return errors.New("civilization guild indicator missing")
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
			out, _, _, x = e.JoyLifeCivilGovernanceCommand(rs[world], rs[n], rs, op, gameconfig.Row{"activityId": int64(816), "minorUserId": target})
			return x
		})
		return out, er
	}
	out, err := call(a, names[0], "getCampServer", 0)
	if err != nil {
		t.Fatal(err)
	}
	camp := base%4 + 101
	rows := out.(map[string]any)["camp"].([]any)
	if len(rows) != 4 {
		t.Fatal(out)
	}
	list := rows[camp-101].(map[string]any)["campUnionTempList"].([]any)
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
		if _, _, _, er := e.JoyLifeCivilGovernanceCommand(rs[world], rs[names[0]], rs, "appointMinorUser", gameconfig.Row{"activityId": int64(816), "minorUserId": base + 4}); er != nil {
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

	marker := func(n string, place int64) error {
		_, er := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, _, _, x := e.JoyLifeCivilGovernanceCommand(rs[world], rs[n], rs, "markPlace", gameconfig.Row{"activityId": int64(816), "placeId": place})
			return x
		})
		return er
	}
	if er := marker(names[2], 13); !IsRefusal(er) {
		t.Fatal("nonofficer marked", er)
	}
	if er := marker(names[0], 101); !IsRefusal(er) {
		t.Fatal("base marked", er)
	}
	markBefore, _ := a.LoadOrCreate(world, makers[world])
	markBeforeRaw, _ := json.Marshal(markBefore)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, _, _, er := e.JoyLifeCivilGovernanceCommand(rs[world], rs[names[0]], rs, "markPlace", gameconfig.Row{"activityId": int64(816), "placeId": int64(13)}); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	markAfter, _ := a.LoadOrCreate(world, makers[world])
	markAfterRaw, _ := json.Marshal(markAfter)
	if string(markBeforeRaw) != string(markAfterRaw) {
		t.Fatal("marker rollback leaked")
	}
	markErrors := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, _, _, x := e.JoyLifeCivilGovernanceCommand(rs[world], rs[names[0]], rs, "markPlace", gameconfig.Row{"activityId": int64(816), "placeId": int64(5 + i)})
				return x
			})
			markErrors <- er
		}(i)
	}
	markWins := 0
	for i := 0; i < 12; i++ {
		er := <-markErrors
		if er == nil {
			markWins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if markWins != 1 {
		t.Fatal("concurrent marker cooldown bypass", markWins)
	}
	now = now.Add(time.Minute)
	if er := marker(names[0], 18); er != nil {
		t.Fatal(er)
	}
	now = now.Add(time.Minute)
	if er := marker(names[0], 13); er != nil {
		t.Fatal(er)
	}
	if er := marker(names[1], 13); !IsRefusal(er) {
		t.Fatal("duplicate officer marker", er)
	}
	if er := marker(names[0], 14); !IsRefusal(er) {
		t.Fatal("marker cooldown bypass", er)
	}
	if er := marker(names[1], 18); er != nil {
		t.Fatal(er)
	}
	check, er := call(a, names[0], "getCampUserList", 0)
	if er != nil {
		t.Fatal(er)
	}
	campView := check.(map[string]any)["camp"].(map[string]any)
	if campView["majorPlaceId"] != int64(13) || campView["minorPlaceId"] != int64(18) {
		t.Fatal("actual marker state", campView)
	}
	// Local faction offices depend on the persisted faction, not current guild membership.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[names[1]]
		if _, er := e.UnionCommand(rs[world], rs, r, "leave", nil); er != nil {
			return er
		}
		v, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		if er != nil {
			return er
		}
		if gameconfig.Number(v.(map[string]any)["userData"].(map[string]any)["lockUnionId"]) != 0 {
			return errors.New("departed guild indicator stale")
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

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err = call(a, names[1], "getCampServer", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["camp"].([]any)[camp-101].(map[string]any)["campUnionTempList"].([]any)) != 2 {
		t.Fatal("current guild distribution stale", out)
	}
	now = now.Add(time.Minute)
	if _, err = call(a, names[0], "appointMinorUser", 0); err != nil {
		t.Fatal(err)
	}
	w, _ := a.LoadOrCreate(world, makers[world])
	push := &JoyLifeCivilGovernancePush{Engine: e, World: world, Server: 1, Camp: camp}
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
		if _, er := e.JoyLifeCivilizationEnergyUse(r, 816, 30); er != nil {
			return er
		}
		out, er := e.JoyLifeCivilizationEquipmentCommand(r, "tripodDraw", 816, 0)
		if er != nil {
			return er
		}
		eq := out.(map[string]any)["equipment"].(*JoyLifeEquipment)
		_, er = e.JoyLifeCivilizationEquipmentCommand(r, "equipmentReplace", 816, eq.EquipmentID)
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
	now = now.Add(7 * 24 * time.Hour)
	if _, err = call(a, names[2], "getCampUserList", 0); !IsRefusal(err) {
		t.Fatal("old period office accepted", err)
	}
}
