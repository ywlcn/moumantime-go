package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSkyBattleTeamDurableCapacityAndMembership(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+25*3600, 0)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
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
	prefix := fmt.Sprintf("sky-team-%d", time.Now().UnixNano())
	baseID := time.Now().UnixNano() % 1000000000000 * 10
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000805, Account: world, Attributes: map[string]any{}}
	}}
	accounts := []string{}
	ids := []int64{}
	for i := 0; i < 5; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		role := teamPveTestRole(t, e, baseID+int64(i), account)
		role.Set(Key(2004, 8029), 1)
		role.Set(Key(1024, 1), 102001)
		accounts = append(accounts, account)
		ids = append(ids, role.ID)
		makers[account] = func() *storage.Role { return role }
	}
	if _, err := a.TransactionMany(makers, func(map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, index int, op string, args gameconfig.Row) (any, error) {
		if args == nil {
			args = gameconfig.Row{}
		}
		args["activityId"] = SkyBattleActivityID
		var out any
		_, err := s.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[index]: makers[accounts[index]]}, func(rs map[string]*storage.Role) error {
			var err error
			out, _, err = e.SkyBattleTeamCommand(rs[world], rs[accounts[index]], op, args)
			return err
		})
		return out, err
	}
	created, err := call(a, 0, "createTeam", gameconfig.Row{"teamName": "三人实测"})
	if err != nil {
		t.Fatal(err)
	}
	id := created.(map[string]any)["team"].(map[string]any)["teamId"].(int64)
	for i := 1; i < 5; i++ {
		if _, err = call(a, i, "applyJoin", gameconfig.Row{"teamId": id}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = call(a, 1, "agreeJoin", gameconfig.Row{"applyPlayerId": ids[2], "agree": true}); !IsRefusal(err) {
		t.Fatal("noncaptain admitted", err)
	}
	var wg sync.WaitGroup
	var count atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := call(s, 0, "agreeJoin", gameconfig.Row{"applyPlayerId": ids[1+i%4], "agree": true})
			if er == nil {
				count.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if count.Load() != 2 {
		t.Fatalf("capacity success %d", count.Load())
	}
	reopened := open()
	defer reopened.Close()
	detail, err := call(reopened, 0, "getTeamDetail", gameconfig.Row{"teamId": id})
	if err != nil {
		t.Fatal(err)
	}
	team := detail.(map[string]any)["team"].(map[string]any)
	members := team["members"].([]any)
	if len(members) != 3 {
		t.Fatal("membership not persisted")
	}
	target := members[1].(map[string]any)["playerId"].(int64)
	targetIndex := int(target - baseID)
	if _, err = call(a, 0, "transferCaptain", gameconfig.Row{"targetPlayerId": target}); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, 0, "kickout", gameconfig.Row{"targetPlayerId": target}); !IsRefusal(err) {
		t.Fatal("former captain retained permission", err)
	}
	rollback := errors.New("intentional rollback")
	_, err = a.TransactionMany(map[string]func() *storage.Role{world: makers[world], accounts[targetIndex]: makers[accounts[targetIndex]]}, func(rs map[string]*storage.Role) error {
		_, _, er := e.SkyBattleTeamCommand(rs[world], rs[accounts[targetIndex]], "quitTeam", gameconfig.Row{"activityId": SkyBattleActivityID})
		if er != nil {
			return er
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	detail, err = call(b, targetIndex, "getTeamDetail", gameconfig.Row{"teamId": id})
	if err != nil || detail.(map[string]any)["team"].(map[string]any)["captainId"].(int64) != target {
		t.Fatal("rollback changed captain", err)
	}
	if _, err = call(b, targetIndex, "quitTeam", nil); err != nil {
		t.Fatal(err)
	}
	entered, err := call(reopened, targetIndex, "enter", nil)
	if err != nil || entered.(map[string]any)["teamId"].(int64) != 0 {
		t.Fatal("quit membership survived", err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = call(a, 0, "getTeamDetail", gameconfig.Row{"teamId": id}); !IsRefusal(err) {
		t.Fatal("old period team accepted", err)
	}
}
