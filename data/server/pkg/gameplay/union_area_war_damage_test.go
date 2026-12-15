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

func TestUnionAreaWarDamageRosterMigration(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	shared := &storage.Role{Attributes: map[string]any{}}
	r := &storage.Role{ID: 71, Attributes: map[string]any{}}
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(1022, 102002), 1)
	d := &UnionAreaWarDefender{RoleID: r.ID, MaxHP: 1000, LeftHP: 250}
	first, _, err := e.territoryFreeze(shared, r, d, 100, 1, 17)
	if err != nil {
		t.Fatal(err)
	}
	hp, maxHP := int64(0), int64(0)
	for _, g := range first.Giants {
		hp += g.HP
		maxHP += g.MaxHP
	}
	if hp != 250 || maxHP != 1000 {
		t.Fatalf("migration healed: %+v", first)
	}
	r.Set(Key(1022, 102003), 1)
	r.Set(Key(2022, 102001), 99)
	frozen, _, err := e.territoryFreeze(shared, r, d, 100, 1, 17)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(frozen)
	if string(a) != string(b) {
		t.Fatal("round roster changed with growth")
	}
	d.LeftHP = 0
	dead, _, err := e.territoryFreeze(shared, r, d, 100, 2, 17)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range dead.Giants {
		if g.HP != 0 {
			t.Fatal("round transition revived dead defender")
		}
	}
}

func TestUnionAreaWarDamageAtomicReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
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
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("territory-damage-%d-world", stamp)
	accounts := []string{}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i := 0; i < 3; i++ {
		acc := fmt.Sprintf("territory-damage-%d-%d", stamp, i)
		accounts = append(accounts, acc)
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(5001, 1)
			r.Set(7001, fmt.Sprintf("领地成员%d", i))
			r.Set(1061, 17)
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(13005, 101000), 10000)
			r.Set(Key(55099, 1), 100)
			r.Set(Key(1022, 102001), 1)
			r.Set(Key(1022, 102002), 1)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for i, acc := range accounts {
			r := rs[acc]
			id := int64(1071)
			if i == 2 {
				id = 1072
			}
			if u.Guilds[id] == nil {
				u.Guilds[id] = &UnionData{ID: id, Leader: r.ID, Members: map[int64]UnionMember{}}
			}
			u.Guilds[id].Members[r.ID] = UnionMember{ID: r.ID, Account: acc}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	p, _, _ := e.activityPeriod()
	now = time.Unix(p+49*3600, 0)
	args := gameconfig.Row{"activityId": 820, "defendUnionId": 1072, "defendId": stamp/1000 + 2}
	query := func(st *storage.Store, acc, op string, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.UnionAreaWarScene(rs[world], rs[acc], rs, op, args)
			if x != nil {
				return x
			}
			if abort {
				return errors.New("forced attack abort")
			}
			return nil
		})
		return out, er
	}
	for _, acc := range accounts[:2] {
		if _, err = query(a, acc, "call", false); err != nil {
			t.Fatal(err)
		}
	}
	// Historical damage predates ledger v1 and has no attributed attacker.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		city, er := readPrivate[*UnionAreaWarCity](rs[world], "union-area-war:city:17:1072")
		if er != nil {
			return er
		}
		city.CurHP -= 100
		city.Defenders[0].LeftHP -= 100
		return writePrivate(rs[world], "union-area-war:city:17:1072", city)
	})
	if err != nil {
		t.Fatal(err)
	}
	field := func(st *storage.Store, op string, fields gameconfig.Row) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.UnionAreaWarField(rs[world], rs[accounts[0]], rs, op, fields)
			return x
		})
		return out, er
	}
	fieldArgs := gameconfig.Row{"activityId": 820, "groupId": 0, "rankId": 0}
	initial, err := field(a, "stronghold_list", fieldArgs)
	if err != nil {
		t.Fatal(err)
	}
	if initial.(map[string]any)["attackUnionId"] != int64(1072) {
		t.Fatal("map lost existing selection")
	}
	before, err := a.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	raw := string(before.Data["union-area-war:city:17:1072"])
	// Neither unavailable real rosters nor insufficient funds may leak any
	// newly frozen roster, damage, debit, or award through the transaction.
	for _, missing := range []bool{true, false} {
		_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if missing {
				rs[accounts[2]].Set(Key(1022, 102001), 0)
				rs[accounts[2]].Set(Key(1022, 102002), 0)
			} else {
				rs[accounts[0]].Set(Key(13005, 101000), 0)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = query(a, accounts[0], "attack", false); !IsRefusal(err) {
			t.Fatalf("missing roster/funds refusal: %v", err)
		}
		w, _ := b.LoadOrCreate(world, makers[world])
		if string(w.Data["union-area-war:city:17:1072"]) != raw {
			t.Fatal("refusal damaged city")
		}
		if len(w.Data[fmt.Sprintf("union-area-war:roster:17:1:%d", stamp/1000+2)]) != 0 {
			t.Fatal("refusal leaked frozen roster")
		}
		_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			rs[accounts[2]].Set(Key(1022, 102001), 1)
			rs[accounts[2]].Set(Key(1022, 102002), 1)
			rs[accounts[0]].Set(Key(13005, 101000), 10000)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = query(a, accounts[0], "attack", true); err == nil {
		t.Fatal("abort missing")
	}
	after, _ := b.LoadOrCreate(world, makers[world])
	r, _ := b.LoadOrCreate(accounts[0], makers[accounts[0]])
	if string(after.Data["union-area-war:city:17:1072"]) != raw || Get(r, Key(13005, 101000)) != 10000 {
		t.Fatal("rollback leaked")
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	damage, reward, paid := int64(0), int64(0), int64(0)
	outputs := []any{}
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			out, er := query(st, accounts[i%2], "attack", false)
			if er != nil {
				t.Error(er)
				return
			}
			v := out.(map[string]any)
			mu.Lock()
			defer mu.Unlock()
			outputs = append(outputs, v)
			if v["ret"].(int64) == 0 {
				damage += v["realDamage"].(int64)
				paid++
				aw := v["awardData"].(*Award)
				for _, n := range aw.Counts {
					reward += n
				}
				ps := v["playerInfo"].([]any)[0].(map[string]any)
				sum := int64(0)
				for _, g := range ps["hurtHp"].([]territoryGiant) {
					sum += g.InitHP - g.HP
				}
				if sum != v["realDamage"] {
					t.Error("hurt sum mismatch")
				}
				if v["sceneData"].(map[string]any)["defenderInfo"] == nil {
					t.Error("last defender missing")
				}
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	w, _ := c.LoadOrCreate(world, makers[world])
	city, err := readPrivate[*UnionAreaWarCity](w, "union-area-war:city:17:1072")
	if err != nil {
		t.Fatal(err)
	}
	if city.CurHP != 900-damage || city.Defenders[0].LeftHP != city.CurHP {
		t.Fatalf("damage conservation %d %+v", damage, city)
	}
	ledger, _, err := e.territoryLedger(w, p, 1, 17)
	if err != nil {
		t.Fatal(err)
	}
	ledgerDamage := int64(0)
	ledgerAttacks := int64(0)
	for _, m := range ledger.Members {
		ledgerDamage += m.Damage
		ledgerAttacks += m.Attacks
	}
	if ledgerDamage != damage || ledgerDamage != 900 || ledgerAttacks != paid || ledger.Baseline[1072] != 900 {
		t.Fatalf("ledger attributed historical damage: %+v damage=%d paid=%d", ledger, damage, paid)
	}
	mapped, err := field(c, "stronghold_list", fieldArgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range mapped.(map[string]any)["areaList"].([]any) {
		row := raw.(map[string]any)
		if row["baseData"].(map[string]any)["unionId"] == int64(1071) && row["damage"] != damage {
			t.Fatal("map damage differs from attack ledger")
		}
		if row["topPlayerName"] != nil {
			t.Fatal("map unknown champion must be null")
		}
	}
	if _, err = field(c, "leave", gameconfig.Row{"activityId": 820}); err != nil {
		t.Fatal(err)
	}
	leaving, _ := c.LoadOrCreate(accounts[0], makers[accounts[0]])
	view, _ := readPrivate[*territoryFieldView](leaving, "union-area-war:field-view")
	if view == nil || view.Active {
		t.Fatal("leave did not end browsing")
	}
	sceneAfter, _ := readPrivate[*UnionAreaWarSceneState](leaving, "union-area-war:scene")
	if sceneAfter == nil || sceneAfter.Target != 1072 {
		t.Fatal("leave erased scene target")
	}
	if _, err = field(c, "stronghold_list", gameconfig.Row{"activityId": 820, "groupId": 99, "rankId": 1}); !IsRefusal(err) {
		t.Fatal("cross group accepted")
	}
	damageQuery := func(op string) (map[string]any, error) {
		var out any
		_, er := c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.UnionAreaWarDamage(rs[world], rs[accounts[0]], rs, op, gameconfig.Row{"activityId": 820, "unionId": 1071})
			return x
		})
		if er != nil {
			return nil, er
		}
		data, _ := json.Marshal(out)
		var result map[string]any
		json.Unmarshal(data, &result)
		return result, nil
	}
	memberDamage, err := damageQuery("union_damage_info")
	if err != nil {
		t.Fatal(err)
	}
	memberSum := float64(0)
	for _, raw := range memberDamage["playerInfo"].([]any) {
		row := raw.(map[string]any)
		memberSum += row["score"].(float64)
		if row["memberName"] == "" {
			t.Fatal("missing real stored member name")
		}
	}
	if memberSum != float64(damage) {
		t.Fatal("member damage not conserved")
	}
	groupDamage, err := damageQuery("union_group_damage_info")
	if err != nil {
		t.Fatal(err)
	}
	info := groupDamage["info"].([]any)
	if len(info) != 1 || info[0].(map[string]any)["score"] != float64(damage) || info[0].(map[string]any)["point"] != float64(0) {
		t.Fatalf("construction score imported: %v", groupDamage)
	}
	// Historical contribution remains attributable after leaving the guild.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[1071].Members, rs[accounts[1]].ID)
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	historic, _ := c.LoadOrCreate(world, makers[world])
	loads, err := UnionAreaWarDamageAccounts(historic, 17)
	if err != nil {
		t.Fatal(err)
	}
	foundFormer := false
	for _, acc := range loads {
		if acc == accounts[1] {
			foundFormer = true
		}
	}
	if !foundFormer {
		t.Fatal("former member missing from discovery")
	}
	retained, err := damageQuery("union_damage_info")
	if err != nil {
		t.Fatal(err)
	}
	if len(retained["playerInfo"].([]any)) != 2 {
		t.Fatal("former damage erased")
	}
	balance := int64(0)
	total := int64(0)
	for _, acc := range accounts[:2] {
		r, _ := c.LoadOrCreate(acc, makers[acc])
		balance += Get(r, Key(13005, 101000))
		s, er := readPrivate[*territoryEnergy](r, "union-area-war:energy")
		if er != nil {
			t.Fatal(er)
		}
		total += s.Total
	}
	if balance != 20000-paid*10+reward || total != paid {
		t.Fatalf("asset conservation balance=%d paid=%d reward=%d total=%d", balance, paid, reward, total)
	}
	// Persisted round roster cannot be rerolled by live growth or acquiring giants.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		rs[accounts[2]].Set(Key(1022, 102003), 1)
		rs[accounts[2]].Set(Key(2022, 102001), 99)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if city.CurHP == 0 {
		out, er := query(c, accounts[0], "attack", false)
		if er != nil || out.(map[string]any)["ret"] != int64(6005) {
			t.Fatalf("destroyed replay %v %v", out, er)
		}
	}
	// Natural recovery starts with no free grant and caps at three.
	now = now.Add(299 * time.Second)
	boundary, er := query(c, accounts[0], "fight_scene", false)
	if er != nil {
		t.Fatal(er)
	}
	if boundary.(map[string]any)["sceneData"].(map[string]any)["playerInfo"].(map[string]any)["energy"] != int64(0) {
		t.Fatal("early energy recovery")
	}
	now = now.Add(time.Second)
	boundary, er = query(c, accounts[0], "fight_scene", false)
	if er != nil {
		t.Fatal(er)
	}
	if boundary.(map[string]any)["sceneData"].(map[string]any)["playerInfo"].(map[string]any)["energy"] != int64(1) {
		t.Fatal("missing exact energy tick")
	}
	now = now.Add(10 * time.Minute)
	out, err := query(c, accounts[0], "fight_scene", false)
	if err != nil {
		t.Fatal(err)
	}
	energy := out.(map[string]any)["sceneData"].(map[string]any)["playerInfo"].(map[string]any)
	if energy["energy"] != int64(3) {
		t.Fatalf("recovery %v", energy)
	}
	// Enemy attacks a two-member city: a free tick is consumed without paid
	// debit, then a late request for the killed leader returns 6007 (city alive).
	args["defendUnionId"] = int64(1071)
	args["defendId"] = stamp / 1000
	if _, err = query(c, accounts[2], "call", false); err != nil {
		t.Fatal(err)
	}
	if _, err = query(c, accounts[2], "fight_scene", false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(300 * time.Second)
	free, err := query(c, accounts[2], "attack", false)
	if err != nil {
		t.Fatal(err)
	}
	freeEnergy := free.(map[string]any)["sceneData"].(map[string]any)["playerInfo"].(map[string]any)
	if freeEnergy["energy"] != int64(0) || freeEnergy["attackCount"] != int64(0) || freeEnergy["attackTotalCount"] != int64(1) {
		t.Fatalf("free debit %v", freeEnergy)
	}
	for i := 0; i < 10; i++ {
		v, er := query(c, accounts[2], "attack", false)
		if er != nil {
			t.Fatal(er)
		}
		ret := v.(map[string]any)["ret"].(int64)
		if ret == 6007 {
			break
		}
		if ret != 0 || i == 9 {
			t.Fatalf("late dead defender ret %v", v)
		}
	}
	now = time.Unix(p+64*3600, 0)
	out, err = query(c, accounts[0], "attack", false)
	if err != nil || out.(map[string]any)["ret"] != int64(6008) {
		t.Fatalf("phase %v %v", out, err)
	}
	nextRound, err := field(c, "stronghold_list", fieldArgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range nextRound.(map[string]any)["areaList"].([]any) {
		row := raw.(map[string]any)
		if row["damage"] != int64(0) {
			t.Fatal("new round reused old damage")
		}
		if row["baseData"].(map[string]any)["unionId"] == int64(1072) && row["curHp"] != int64(0) {
			t.Fatal("map round reset healed city")
		}
	}
	checkDamageRound := func(wantRound float64) {
		t.Helper()
		members, er := damageQuery("union_damage_info")
		if er != nil {
			t.Fatal(er)
		}
		if members["round"] != wantRound {
			t.Fatalf("damage round: %v", members)
		}
		for _, raw := range members["playerInfo"].([]any) {
			if raw.(map[string]any)["score"] != float64(0) {
				t.Fatal("new round reused member damage")
			}
		}
		groups, er := damageQuery("union_group_damage_info")
		if er != nil {
			t.Fatal(er)
		}
		rows := groups["info"].([]any)
		// stronghold_list above legitimately creates the empty second-round ledger.
		if len(rows) != 2 || rows[0].(map[string]any)["round"] != float64(1) || rows[0].(map[string]any)["score"] != float64(damage) || rows[1].(map[string]any)["round"] != float64(2) || rows[1].(map[string]any)["score"] != float64(0) {
			t.Fatalf("historical damage lost or invented: %v", groups)
		}
	}
	checkDamageRound(2)
	_, end, _ := e.activityPeriod()
	now = time.Unix(end, 0)
	checkDamageRound(3)
	if file := os.Getenv("UNION_AREA_WAR_ATTACK_CORE_FIXTURE"); file != "" {
		data, _ := json.MarshalIndent(outputs, "", "  ")
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("dualStore=%t paid=%d damage=%d reward=%d third reopen conserved", a != b, paid, damage, reward)
}
