package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifeCivilActivityChatDetailChatAndEnergy(t *testing.T) {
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
		if f := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); f != "" {
			s, er = storage.OpenConfig(f)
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
	prefix := fmt.Sprintf("joy-bootstrap-%d", time.Now().UnixNano())
	server := time.Now().UnixMilli()
	id := server * 100
	actor, peer, enemy := prefix+"-actor", prefix+"-peer", prefix+"-enemy"
	makers := map[string]func() *storage.Role{}
	for account, offset := range map[string]int64{actor: 0, peer: 4, enemy: 1} {
		makers[account] = func() *storage.Role {
			r := &storage.Role{ID: id + offset, Account: account, Attributes: map[string]any{"1061": server}}
			r.Set(Key(2004, 5150), true)
			return r
		}
	}
	rs, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, r := range rs {
			if _, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.ActivityDetail(rs[actor], 816)
	if err != nil {
		t.Fatal(err)
	}
	detail := out.(map[string]any)["detailConfig"].(map[string]any)
	common := detail["commonConfig"].(map[string]any)
	vals := map[string]string{}
	for _, v := range common["paramConfig"].([]any) {
		r := v.(map[string]any)
		vals[r["param"].(string)] = r["value"].(string)
	}
	if vals["XIUXIAN_ENERGY_ITEM_ID"] != "173112" || vals["XIUXIAN_PVP_PROFILE_RADIUS"] != "1001;30|2001;35|3001;40" {
		t.Fatal(vals)
	}
	if len(common["paramConfig"].([]any)) < 40 {
		t.Fatal("missing params")
	}
	published := false
	for _, raw := range e.ActivityMain(rs[actor]) {
		if raw.(map[string]any)["activityId"] == JoyLifeCivilizationActivityID {
			published = true
		}
	}
	if !published {
		t.Fatal("unlocked activity not published")
	}
	wire := "3-816"
	scope, err := e.ChatScope(rs[actor], wire)
	if err != nil {
		t.Fatal(err)
	}
	if other, er := e.ChatScope(rs[peer], wire); er != nil || other != scope {
		t.Fatal(other, er)
	}
	if other, er := e.ChatScope(rs[enemy], wire); er != nil || other != scope {
		t.Fatal("enemy chat access", er)
	}
	for _, bad := range []string{"3-816,0", "3-0816", "3-817", "3-816,1,2"} {
		if _, er := e.ChatScope(rs[actor], bad); !IsRefusal(er) {
			t.Fatal(bad, er)
		}
	}
	foreign := &storage.Role{ID: rs[actor].ID, Account: rs[actor].Account, Attributes: map[string]any{}, Data: rs[actor].Data, State: rs[actor].State}
	for k, v := range rs[actor].Attributes {
		foreign.Attributes[k] = v
	}
	foreign.Set(1061, server+1)
	if other, er := e.ChatScope(foreign, wire); er != nil || other == scope {
		t.Fatal("server scope leak", other, er)
	}
	makers2 := map[string]func() *storage.Role{actor: makers[actor], scope: func() *storage.Role { return ChatInitial(scope) }}
	send := func(s *storage.Store, rollback bool) error {
		_, er := s.TransactionMany(makers2, func(rs map[string]*storage.Role) error {
			_, er := e.ChatSend(rs[scope], rs[actor], wire, "隔离阵营联机验证", 1)
			if er == nil && rollback {
				return errors.New("rollback")
			}
			return er
		})
		return er
	}
	if er := send(a, true); er == nil || er.Error() != "rollback" {
		t.Fatal(er)
	}
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 != 0 && os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
			s = b
		}
		go func(s *storage.Store) { results <- send(s, false) }(s)
	}
	wins := 0
	for i := 0; i < 12; i++ {
		er := <-results
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatalf("sends=%d", wins)
	}
	c := open()
	defer c.Close()
	room, err := c.LoadOrCreate(scope, makers2[scope])
	if err != nil {
		t.Fatal(err)
	}
	msgs, _, err := ChatRead(room, 0)
	if err != nil || len(msgs) != 1 || msgs[0].SenderID != id {
		t.Fatal(msgs, err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, er := e.ChatScope(rs[actor], wire); !IsRefusal(er) {
		t.Fatal("old faction reused next period", er)
	}
}
