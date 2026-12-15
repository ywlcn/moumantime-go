package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSixCampBaseActualGroupsConcurrentEnterRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	e.Identity, err = serveridentity.New(7, 23, []int64{7, 41})
	if err != nil {
		t.Fatal(err)
	}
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
	base := stamp%1000000000000 + 1000000
	world := fmt.Sprintf("six-camp-%d-world", stamp)
	actor := fmt.Sprintf("six-camp-%d-actor", stamp)
	initial := func(acc string, id int64) *storage.Role {
		r := &storage.Role{Account: acc, ID: id, Attributes: map[string]any{}}
		r.Set(Key(2004, 1034), true)
		return r
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return initial(world, base) }, actor: func() *storage.Role { return initial(actor, base+1) }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{base + 2: {ID: base + 2, ServerID: 41, Name: "六国测试联盟", Leader: base + 1, Flag: 1, Members: map[int64]UnionMember{base + 1: {ID: base + 1, Account: actor}}}}}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, op string, args gameconfig.Row) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.SixCampBase(rs[world], rs[actor], op, args)
			return er
		})
		return out, er
	}
	args := gameconfig.Row{"activityId": SixCampActivityID, "floorId": int64(10000), "groupId": int64(1)}
	if _, er := call(a, "ping", args); !IsRefusal(er) {
		t.Fatal("ping without entry accepted", er)
	}
	data, err := call(a, "playerBaseData", gameconfig.Row{"activityId": SixCampActivityID})
	if err != nil {
		t.Fatal(err)
	}
	row := data.(map[string]any)
	if row["unionId"] != base+2 || row["group"] != int64(1) || row["selfRank"] != int64(1) || row["camp"] != int64(1) {
		t.Fatal("incorrect real membership", data)
	}
	abort := errors.New("six camp forced rollback")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampBase(rs[world], rs[actor], "enter", args); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	rolled, err := b.LoadOrCreate(actor, makers[actor])
	if err != nil || Get(rolled, 26147) != 0 {
		t.Fatal("entry leaked after rollback", err)
	}
	if _, er := call(b, "ping", args); !IsRefusal(er) {
		t.Fatal("aborted subscription persisted", er)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if _, er := call(s, "enter", args); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	entry, err := call(c, "enter", args)
	if err != nil {
		t.Fatal(err)
	}
	if _, er := call(c, "ping", args); er != nil {
		t.Fatal(er)
	}
	saved, err := c.LoadOrCreate(actor, makers[actor])
	if err != nil || Get(saved, 26147) != 1 {
		t.Fatal("entry not durable", err)
	}
	group, err := call(c, "getGroupList", args)
	if err != nil {
		t.Fatal(err)
	}
	if len(group.(map[string]any)["groupInfoList"].([]any)) != 1 {
		t.Fatal("invented enemy unions")
	}
	if group.(map[string]any)["groupInfoList"].([]any)[0].(map[string]any)["serverId"] != int64(41) {
		t.Fatal("union origin inferred from sequential ID", group)
	}
	detail, err := e.SixCampDetail(saved, SixCampActivityID)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_FIXTURE"); p != "" {
		dt, er := saved.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"main": e.SixCampMain(), "detail": detail, "base": data, "group": group, "enter": entry, "attributes": dt}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		rs[actor].Set(17147, 7)
		rs[actor].Set(18147, now.Unix()-120)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, er := call(c, "enter", args); er != nil {
		t.Fatal(er)
	}
	preserved, er := c.LoadOrCreate(actor, makers[actor])
	if er != nil || Get(preserved, 17147) != 7 || Get(preserved, 18147) != now.Unix()-120 {
		t.Fatal("reentry reset morale state", er)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[base+2].Members, base+1)
		u.Guilds[base+3] = &UnionData{ID: base + 3, Name: "同组转入联盟", Leader: base + 1, Flag: 2, Members: map[int64]UnionMember{base + 1: {ID: base + 1, Account: actor}}}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, er := call(c, "ping", args); !IsRefusal(er) {
		t.Fatal("same-group union transfer retained subscription", er)
	}
	if _, er := call(c, "enter", args); er != nil {
		t.Fatal(er)
	}
	transferred, er := c.LoadOrCreate(actor, makers[actor])
	if er != nil || Get(transferred, 26147) != 2 || Get(transferred, 17147) != 7 || Get(transferred, 18147) != now.Unix()-120 {
		t.Fatal("transfer failed to refresh camp or reset state", er)
	}
	if _, er := call(c, "ping", args); er != nil {
		t.Fatal(er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, er := call(c, "ping", args); !IsRefusal(er) {
		t.Fatal("old round subscription reused", er)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[base+3].Members, base+1)
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, er := call(c, "enter", args); !IsRefusal(er) {
		t.Fatal("left union entered", er)
	}
}
