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

func TestPrivateChatMySQLConcurrentInboxAndReload(t *testing.T) {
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
	base := stamp%1000000000000 + 20000000000
	accounts := []string{fmt.Sprintf("private-a-%d", stamp), fmt.Sprintf("private-b-%d", stamp), fmt.Sprintf("private-recipient-%d", stamp)}
	initial := map[string]func() *storage.Role{}
	for i, name := range accounts {
		id := base + int64(i)
		initial[name] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: name, Attributes: map[string]any{}}
			r.Set(1061, base)
			r.Set(Key(2004, 6400), 1)
			return r
		}
		if _, err = a.LoadOrCreate(name, initial[name]); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i, store := range []*storage.Store{a, b} {
		name := accounts[i]
		wire := fmt.Sprintf("1019-%d,%d", base+int64(i), base+2)
		scope, er := e.ChatScope(initial[name](), wire)
		if er != nil {
			t.Fatal(er)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := store.TransactionMany(map[string]func() *storage.Role{name: initial[name], accounts[2]: initial[accounts[2]], scope: func() *storage.Role { return ChatInitial(scope) }}, func(rs map[string]*storage.Role) error {
				_, _, er := e.ChatPrivateSend(rs[scope], rs[name], rs[accounts[2]], wire, "并发私聊持久化验证", 1)
				return er
			})
			errs <- er
		}()
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	c, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r, err := c.LoadOrCreate(accounts[2], initial[accounts[2]])
	if err != nil {
		t.Fatal(err)
	}
	list, seq, err := e.ChatPrivateUnread(r)
	if err != nil || len(list) != 2 || seq != 2 {
		t.Fatalf("lost unread entries=%d seq=%d error=%v", len(list), seq, err)
	}
	for _, v := range list {
		if v.UnreadCount != 1 {
			t.Fatal("incorrect unread count")
		}
	}
	messages, last, err := e.ChatPrivateRead(r, 0)
	if err != nil || len(messages) != 2 || last != 2 {
		t.Fatal("lost inbox messages", err)
	}
	_, err = c.Transaction(accounts[2], initial[accounts[2]], func(r *storage.Role) error { return ChatPrivateClear(r, fmt.Sprintf("1019-%d,%d", base, base+2)) })
	if err != nil {
		t.Fatal(err)
	}
	r, err = a.LoadOrCreate(accounts[2], initial[accounts[2]])
	if err != nil {
		t.Fatal(err)
	}
	list, _, err = e.ChatPrivateUnread(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		want := int64(1)
		if v.FriendPlayerID == base {
			want = 0
		}
		if v.UnreadCount != want {
			t.Fatal("clear changed other conversation or stale cache")
		}
	}
}
