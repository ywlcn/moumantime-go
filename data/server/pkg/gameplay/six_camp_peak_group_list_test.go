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

func TestSixCampPeakGroupListActualRoster(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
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
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("peak-%d-world", stamp)
	accounts := []string{fmt.Sprintf("peak-%d-one", stamp), fmt.Sprintf("peak-%d-two", stamp), fmt.Sprintf("peak-%d-late", stamp)}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, acc := range accounts {
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(Key(2004, 1034), 1)
			r.Set(1061, 1)
			r.Set(7001, "Leader "+acc)
			r.Set(19147, 777)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Name: "Real A", BuildValue: 20, Leader: rs[accounts[0]].ID, Members: map[int64]UnionMember{rs[accounts[0]].ID: {ID: rs[accounts[0]].ID, Account: accounts[0]}}}, 72: {ID: 72, Name: "Real B", BuildValue: 30, Leader: rs[accounts[1]].ID, Members: map[int64]UnionMember{rs[accounts[1]].ID: {ID: rs[accounts[1]].ID, Account: accounts[1]}}}}})
	}); err != nil {
		t.Fatal(err)
	}
	args := gameconfig.Row{"activityId": 815}
	var fixture map[string]any
	check := func(rs map[string]*storage.Role) error {
		out, er := e.SixCampPeakBootstrap(rs[world], rs[accounts[0]], "getPeakCampJoinList", args)
		if er != nil {
			return er
		}
		list := out.(map[string]any)["candidateList"].([]any)
		if len(list) != 2 || list[0].(map[string]any)["unionId"] != int64(72) {
			return errors.New("wrong actual roster")
		}
		base, er := e.SixCampPeakBootstrap(rs[world], rs[accounts[0]], "playerBaseData", args)
		if er != nil {
			return er
		}
		if base.(map[string]any)["selfRank"] != int64(2) {
			return errors.New("wrong actual rank")
		}
		history, er := e.SixCampPeakBootstrap(rs[world], rs[accounts[0]], "getImperialRecord", args)
		if er != nil {
			return er
		}
		if len(history.(map[string]any)["records"].([]SixCampPeakImperialRecord)) != 0 {
			return errors.New("fabricated emperor")
		}
		if e.Sec() >= start+86400 {
			before, _ := json.Marshal(rs[accounts[0]])
			groups, ge := e.SixCampPeakGroupList(rs[world], rs[accounts[0]], rs, gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
			if ge != nil {
				return ge
			}
			rows := groups.(map[string]any)["groupInfoList"].([]any)
			if len(rows) != 2 || rows[0].(map[string]any)["masterName"] != "Leader "+accounts[1] || rows[0].(map[string]any)["camp"] != int64(101) {
				return errors.New("wrong frozen actual group")
			}
			after, _ := json.Marshal(rs[accounts[0]])
			if string(before) != string(after) {
				return errors.New("actor changed by group query")
			}
		}
		fixture = map[string]any{"join": out, "base": base, "history": history}
		return nil
	}
	abort := errors.New("abort")
	if err = tx(a, func(rs map[string]*storage.Role) error {
		if er := check(rs); er != nil {
			return er
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		if len(rs[world].Data["six-camp-peak:world"]) != 0 {
			return errors.New("rollback leak")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+86400, 0)
	if err = tx(a, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampPeakGroupList(rs[world], rs[accounts[0]], rs, gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}); er != nil {
			return er
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		if len(rs[world].Data["six-camp-peak:world"]) != 0 {
			return errors.New("group freeze rollback leaked")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 != 0 {
				s = b
			}
			errs <- tx(s, func(rs map[string]*storage.Role) error {
				_, er := e.SixCampPeakGroupList(rs[world], rs[accounts[i%2]], rs, gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
				return er
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		u.Guilds[71].BuildValue = 999
		late := rs[accounts[2]]
		u.Guilds[71].Members[late.ID] = UnionMember{ID: late.ID, Account: late.Account}
		return writePrivate(rs[world], "unions", u)
	}); err != nil {
		t.Fatal(err)
	}
	c := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		c = open()
		defer c.Close()
	}
	if err = tx(c, func(rs map[string]*storage.Role) error {
		if er := check(rs); er != nil {
			return er
		}
		out, er := e.SixCampPeakBootstrap(rs[world], rs[accounts[2]], "playerBaseData", args)
		if er != nil {
			return er
		}
		if out.(map[string]any)["qualificationType"] != int64(0) {
			return errors.New("late participant admitted")
		}
		for _, id := range []int64{812, 227, 230, 260, 264} {
			if _, er = e.SixCampPeakBootstrap(rs[world], rs[accounts[0]], "getPeakCampJoinList", gameconfig.Row{"activityId": id}); !IsRefusal(er) {
				return errors.New("variant leak")
			}
		}
		if len(rs[world].Data["six-camp:world"]) > 0 {
			return errors.New("normal world touched")
		}
		if _, er = e.SixCampPeakGroupList(rs[world], rs[accounts[2]], rs, gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}); !IsRefusal(er) {
			return errors.New("late member group admitted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("SIX_PEAK_SEED"); p != "" {
		raw, _ := json.Marshal(map[string]any{"world": world, "accounts": accounts, "now": now.Unix(), "fixture": fixture})
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	now = time.Unix(start+7*86400+3600, 0)
	if err = tx(a, func(rs map[string]*storage.Role) error {
		out, er := e.SixCampPeakBootstrap(rs[world], rs[accounts[0]], "getPeakCampJoinList", args)
		if er != nil {
			return er
		}
		if out.(map[string]any)["candidateList"].([]any)[0].(map[string]any)["unionId"] != int64(71) {
			return errors.New("period not reset")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
