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

func TestWonderlandBootstrapChatDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-chat-%d", time.Now().UnixNano())
	server := time.Now().UnixMilli()
	id := server * 100
	actor, peer, enemy := prefix+"-actor", prefix+"-peer", prefix+"-enemy"
	makers := map[string]func() *storage.Role{}
	for account, offset := range map[string]int64{actor: 0, peer: 4, enemy: 1} {
		makers[account] = func() *storage.Role {
			r := &storage.Role{ID: id + offset, Account: account, Attributes: map[string]any{"1061": server}}
			r.Set(Key(2004, 6160), true)
			return r
		}
	}
	rs, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	wire := "3-819"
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
	for _, bad := range []string{"3-819,0", "3-0819", "3-817", "3-819,1,2"} {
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
	if next, er := e.ChatScope(rs[actor], wire); er != nil || next == scope {
		t.Fatal("period leak", er)
	}
	rs[actor].Set(Key(2004, 6160), 0)
	if _, er := e.ChatScope(rs[actor], wire); !IsRefusal(er) {
		t.Fatal("locked", er)
	}
}
