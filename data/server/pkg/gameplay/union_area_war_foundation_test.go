package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestUnionAreaWarFoundationRealServers(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC) }}
	var st *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		st, err = storage.OpenConfig(p)
	} else {
		st, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("territory-realms-%d-world", stamp)
	accounts := []string{fmt.Sprintf("territory-realms-%d-a", stamp), fmt.Sprintf("territory-realms-%d-b", stamp), fmt.Sprintf("territory-realms-%d-cross-member", stamp)}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, a := range accounts {
		makers[a] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: a, Attributes: map[string]any{}}
			r.Set(1061, int64(17))
			if i > 0 {
				r.Set(1061, 29)
			}
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(55099, 1), int64(1000+i*9000))
			return r
		}
	}
	_, err = st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		a, b, c := rs[accounts[0]], rs[accounts[1]], rs[accounts[2]]
		u := &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: a.ID, Members: map[int64]UnionMember{a.ID: {ID: a.ID, Account: a.Account}, c.ID: {ID: c.ID, Account: c.Account}}}, 72: {ID: 72, Leader: b.ID, Members: map[int64]UnionMember{b.ID: {ID: b.ID, Account: b.Account}}}}}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		// A stale transaction participant set must request a refresh, never invent a role.
		stale := map[string]*storage.Role{a.Account: a, c.Account: c}
		if _, er := e.UnionAreaWarFoundation(rs[world], a, stale, "baseInfo", gameconfig.Row{"activityId": 820}); !errors.Is(er, ErrUnionParticipants) {
			return fmt.Errorf("missing participant: %v", er)
		}
		for i, actor := range []*storage.Role{a, b} {
			base, er := e.UnionAreaWarFoundation(rs[world], actor, rs, "baseInfo", gameconfig.Row{"activityId": 820})
			if er != nil {
				return er
			}
			if base.(map[string]any)["selfRank"] != int64(1) {
				return fmt.Errorf("cross-server rank leak: %v", base)
			}
			out, er := e.UnionAreaWarFoundation(rs[world], actor, rs, "group_info", gameconfig.Row{"activityId": 820, "groupId": 1, "danId": 1})
			if er != nil {
				return er
			}
			rows := out.(map[string]any)["groupInfo"].([]any)
			if len(rows) != 1 {
				return fmt.Errorf("cross-server group leak: %v", out)
			}
			row := rows[0].(map[string]any)
			if row["unionId"] != int64(71+i) || row["serverId"] != Get(actor, 1061) {
				return fmt.Errorf("wrong owner: %v", row)
			}
		}
		out, er := e.UnionAreaWarFoundation(rs[world], c, rs, "baseInfo", gameconfig.Row{"activityId": 820})
		if er != nil {
			return er
		}
		if out.(map[string]any)["selfRank"] != int64(0) {
			return errors.New("foreign member inherited leader realm")
		}
		aWorld, er := readPrivate[*UnionAreaWarWorld](rs[world], "union-area-war:world:17")
		if er != nil {
			return er
		}
		if len(aWorld.Entries) != 1 || aWorld.Entries[0].Power != 1000 || len(aWorld.Entries[0].Members) != 1 {
			return fmt.Errorf("foreign power/member included: %+v", aWorld)
		}
		bWorld, er := readPrivate[*UnionAreaWarWorld](rs[world], "union-area-war:world:29")
		if er != nil {
			return er
		}
		if bWorld.ServerID != 29 || len(bWorld.Entries) != 1 {
			return errors.New("second realm missing")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var reopened *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		reopened, err = storage.OpenConfig(p)
	} else {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	for _, server := range []int64{17, 29} {
		v, er := readPrivate[*UnionAreaWarWorld](r, fmt.Sprintf("union-area-war:world:%d", server))
		if er != nil || v == nil || v.ServerID != server || len(v.Entries) != 1 || v.Entries[0].ServerID != server {
			t.Fatalf("reopen realm %d: %v %v", server, v, er)
		}
	}
}

func TestUnionAreaWarFoundationConcurrentReopen(t *testing.T) {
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
	base := fmt.Sprintf("territory-%d", stamp)
	world := base + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
	}}
	accounts := []string{}
	ids := map[string]int64{}
	for i := 0; i < 8; i++ {
		acc := fmt.Sprintf("%s-%d", base, i)
		accounts = append(accounts, acc)
		id := stamp/1000 + int64(i)
		ids[acc] = id
		makers[acc] = func() *storage.Role {
			r := &storage.Role{Account: acc, ID: id, Attributes: map[string]any{}}
			r.Set(1061, 17)
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(55099, 1), int64(100+i))
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for i, acc := range accounts {
			id := int64(i + 1)
			u.Guilds[id] = &UnionData{ID: id, Name: fmt.Sprint(id), Leader: ids[acc], Members: map[int64]UnionMember{ids[acc]: {ID: ids[acc], Account: acc}}}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(st *storage.Store, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			o, er := e.UnionAreaWarFoundation(rs[world], rs[accounts[7]], rs, "baseInfo", gameconfig.Row{"activityId": 820})
			if er != nil {
				return er
			}
			r := o.(map[string]any)
			if r["selfRank"] != int64(1) || r["group"] != int64(1) {
				return fmt.Errorf("actual power ranking %v", o)
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return er
	}
	if run(a, true) == nil {
		t.Fatal("rollback absent")
	}
	r, _ := b.LoadOrCreate(world, makers[world])
	if len(r.Data["union-area-war:world:17"]) != 0 {
		t.Fatal("rollback leaked")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := run(st, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(world, makers[world])
	state, err := readPrivate[*UnionAreaWarWorld](r, "union-area-war:world:17")
	if err != nil || state.Frozen == 0 || len(state.Entries) != 8 {
		t.Fatal("reopen snapshot", err, state)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		rs[accounts[0]].Set(Key(55099, 1), 99999)
		groups, er := e.UnionAreaWarFoundation(rs[world], rs[accounts[0]], rs, "groupDanInfo", gameconfig.Row{"activityId": 820})
		if er != nil {
			return er
		}
		if len(groups.(map[string]any)["groupMsgs"].([]any)) != 2 {
			return errors.New("group count")
		}
		out, er := e.UnionAreaWarFoundation(rs[world], rs[accounts[0]], rs, "group_info", gameconfig.Row{"activityId": 820, "groupId": 0, "danId": 0})
		if er != nil {
			return er
		}
		if out.(map[string]any)["groupId"] != int64(2) {
			return errors.New("frozen ranking changed")
		}
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[1].Members, ids[accounts[0]])
		u.Guilds[8].Members[ids[accounts[0]]] = UnionMember{ID: ids[accounts[0]], Account: accounts[0]}
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		out, er = e.UnionAreaWarFoundation(rs[world], rs[accounts[0]], rs, "baseInfo", gameconfig.Row{"activityId": 820})
		if er != nil {
			return er
		}
		if out.(map[string]any)["selfRank"] != int64(0) {
			return errors.New("borrowed signup qualification")
		}
		_, er = e.UnionAreaWarFoundation(rs[world], rs[accounts[0]], rs, "group_info", gameconfig.Row{"activityId": 820, "groupId": 99, "danId": 1})
		if !IsRefusal(er) {
			return errors.New("foreign group accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(state.Period+7*86400+12*3600, 0)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		out, er := e.UnionAreaWarFoundation(rs[world], rs[accounts[0]], rs, "baseInfo", gameconfig.Row{"activityId": 820})
		if er != nil {
			return er
		}
		if out.(map[string]any)["selfRank"] != int64(1) {
			return errors.New("new week membership not rebuilt")
		}
		_, er = e.UnionAreaWarFoundation(rs[world], rs[accounts[0]], rs, "groupDanInfo", gameconfig.Row{"activityId": 820})
		if !IsRefusal(er) {
			return errors.New("signup group accepted")
		}
		rs[accounts[0]].Set(Key(2004, 1022), 0)
		_, er = e.UnionAreaWarFoundation(rs[world], rs[accounts[0]], rs, "baseInfo", gameconfig.Row{"activityId": 820})
		if !IsRefusal(er) {
			return errors.New("locked actor accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(state.Period+7*86400+30*3600, 0)
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		r.Set(Key(2004, 1022), 1)
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		member := u.Guilds[8].Members[r.ID]
		member.Joined = now.Unix()
		u.Guilds[8].Members[r.ID] = member
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		out, er := e.UnionAreaWarFoundation(rs[world], r, rs, "baseInfo", gameconfig.Row{"activityId": 820})
		if er != nil {
			return er
		}
		if out.(map[string]any)["selfRank"] != int64(0) {
			return errors.New("joined after signup cutoff qualified")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

}
