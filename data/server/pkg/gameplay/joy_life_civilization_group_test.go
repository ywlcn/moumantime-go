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

func TestJoyLifeCivilGroupTransactions(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-civil-group-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 4; i++ {
		n := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, n)
		id := base + i*4
		if i == 3 {
			id++
		}
		makers[n] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: n, Attributes: map[string]any{"1061": int64(1)}}
			r.Set(Key(2004, 5150), true)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[n], rs, "enterSectMount", gameconfig.Row{"activityId": int64(816)}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var flag int64
		for _, row := range cfg.Tables["UnionFlag"] {
			if row.N("limit_lv") == 0 && row.N("item") == 0 {
				flag = row.N("tid")
				break
			}
		}
		for i, n := range names {
			r := rs[n]
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(13005, 101000), 1000000)
			if _, er := e.UnionCommand(rs[world], rs, r, "create", map[string]any{"name": fmt.Sprintf("测试%d", i), "declare": "真实测试联盟", "flag": flag}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(st *storage.Store, abort bool) (string, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			before, _ := json.Marshal(rs)
			out, er = e.JoyLifeCivilActivityGroup(rs[world], rs[names[0]])
			if er != nil {
				return er
			}
			after, _ := json.Marshal(rs)
			if string(before) != string(after) {
				return errors.New("read mutated state")
			}
			if abort {
				return errors.New("forced rollback")
			}
			return nil
		})
		raw, _ := json.Marshal(out)
		return string(raw), er
	}
	baseline, err := call(a, false)
	if err != nil {
		t.Fatal(err)
	}
	var group struct {
		ServerList     []int64
		JoinMemberList []any
		UnionInfoList  []any
	}
	if er := json.Unmarshal([]byte(baseline), &group); er != nil || len(group.ServerList) != 1 || len(group.JoinMemberList) != 4 || len(group.UnionInfoList) != 4 {
		t.Fatal("real group", baseline, er)
	}
	if _, er := call(a, true); er == nil {
		t.Fatal("rollback")
	}
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			st := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				st = b
			}
			out, er := call(st, false)
			if er == nil && out != baseline {
				er = errors.New("group drift")
			}
			ch <- er
		}(i)
	}
	for i := 0; i < 12; i++ {
		if er := <-ch; er != nil {
			t.Fatal(er)
		}
	}
	c := open()
	defer c.Close()
	if out, er := call(c, false); er != nil || out != baseline {
		t.Fatal("reopen", out, er)
	}
	now = now.Add(7 * 24 * time.Hour)
	out, er := call(c, false)
	if er != nil {
		t.Fatal(er)
	}
	if er = json.Unmarshal([]byte(out), &group); er != nil || len(group.JoinMemberList) != 0 || len(group.UnionInfoList) != 0 {
		t.Fatal("stale participants", out, er)
	}
}
