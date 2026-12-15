package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestChatMySQLConcurrentHistoryAndReload(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	a, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	stamp := time.Now().UnixNano()
	sid := stamp%1000000000000 + 10000000000
	accounts := []string{fmt.Sprintf("chat-test-a-%d", stamp), fmt.Sprintf("chat-test-b-%d", stamp)}
	initial := map[string]func() *storage.Role{}
	var scope string
	for i, account := range accounts {
		id := sid + int64(i)
		initial[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(1061, sid)
			return r
		}
		r, err := a.LoadOrCreate(account, initial[account])
		if err != nil {
			t.Fatal(err)
		}
		scope, err = e.ChatScope(r, "1-")
		if err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i, s := range []*storage.Store{a, b} {
		account := accounts[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.TransactionMany(map[string]func() *storage.Role{account: initial[account], scope: func() *storage.Role { return ChatInitial(scope) }}, func(rs map[string]*storage.Role) error {
				_, err := e.ChatSend(rs[scope], rs[account], "1-", "跨实例历史验证", 1)
				return err
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	room, err := c.LoadOrCreate(scope, func() *storage.Role { return ChatInitial(scope) })
	if err != nil {
		t.Fatal(err)
	}
	list, last, err := ChatRead(room, 0)
	if err != nil || len(list) != 2 || last != 2 || list[0].ID != 1 || list[1].ID != 2 || list[0].SenderID == list[1].SenderID {
		t.Fatalf("lost concurrent messages count=%d last=%d err=%v", len(list), last, err)
	}
	list, last, err = ChatRead(room, 1)
	if err != nil || len(list) != 1 || last != 2 {
		t.Fatal("incremental history", err)
	}
}
