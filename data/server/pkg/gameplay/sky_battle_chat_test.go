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

func TestSkyBattleChatMembershipAndHistory(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+86400+100, 0)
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
	s := open()
	defer s.Close()
	prefix := fmt.Sprintf("sky-chat-%d", time.Now().UnixNano())
	world := prefix + "-world"
	a, b := prefix+"-a", prefix+"-b"
	base := time.Now().UnixNano() % 1000000000000
	r := teamPveTestRole(t, e, base, a)
	p := teamPveTestRole(t, e, base+1, b)
	for _, v := range []*storage.Role{r, p} {
		v.Set(Key(2004, 8029), 1)
		v.Set(1061, base)
		v.Set(Key(1024, 1), 102001)
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, a: func() *storage.Role { return r }, b: func() *storage.Role { return p }}
	var id int64
	if _, err := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		out, _, err := e.SkyBattleTeamCommand(rs[world], rs[a], "createTeam", gameconfig.Row{"activityId": 805, "teamName": "聊天实队"})
		if err != nil {
			return err
		}
		id = out.(map[string]any)["team"].(map[string]any)["teamId"].(int64)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wire := fmt.Sprintf("1004-805,%d", id)
	scope, err := e.SkyBattleChatScopeName(r, wire)
	if err != nil {
		t.Fatal(err)
	}
	makers[scope] = func() *storage.Role { return ChatInitial(scope) }
	if _, err = s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.SkyBattleChatScope(rs[world], rs[b], wire); !IsRefusal(er) {
			t.Fatal("outsider read", er)
		}
		if _, _, er := e.SkyBattleTeamCommand(rs[world], rs[b], "applyJoin", gameconfig.Row{"activityId": 805, "teamId": id}); er != nil {
			return er
		}
		_, _, er := e.SkyBattleTeamCommand(rs[world], rs[a], "agreeJoin", gameconfig.Row{"activityId": 805, "applyPlayerId": p.ID, "agree": true})
		return er
	}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var count atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, err := e.SkyBattleChatSend(rs[world], rs[scope], rs[a], wire, "真实队伍消息", 1)
				return err
			})
			if er == nil {
				count.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal("chat rate bound", count.Load())
	}
	rollback := errors.New("forced chat rollback")
	if _, err = s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.SkyBattleChatSend(rs[world], rs[scope], rs[b], wire, "回滚消息", 1); er != nil {
			return er
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	other := open()
	defer other.Close()
	if _, err = other.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		list, _, er := ChatRead(rs[scope], 0)
		if er != nil {
			return er
		}
		if len(list) != 1 || list[0].SenderID != r.ID || list[0].RoomID != wire {
			t.Fatal(list)
		}
		_, _, er = e.SkyBattleTeamCommand(rs[world], rs[a], "kickout", gameconfig.Row{"activityId": 805, "targetPlayerId": p.ID})
		if er != nil {
			return er
		}
		if _, er = e.SkyBattleChatScope(rs[world], rs[b], wire); !IsRefusal(er) {
			t.Fatal("kicked read accepted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	pub, _ := e.SkyBattleChatScopeName(r, "3-805")
	p.Set(1061, 2)
	different, _ := e.SkyBattleChatScopeName(p, "3-805")
	if pub == different {
		t.Fatal("server leak")
	}
	now = now.Add(7 * 24 * time.Hour)
	next, _ := e.SkyBattleChatScopeName(r, "3-805")
	if pub == next {
		t.Fatal("period leak")
	}
}
