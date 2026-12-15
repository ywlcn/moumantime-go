package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func unionMetadataEngine(t *testing.T) *Engine {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
}
func unionMetadataFixture(e *Engine) (*storage.Role, map[string]*storage.Role, *storage.Role) {
	shared := &storage.Role{ID: 9000000000003, Account: "\x00union-metadata-test", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{shared.Account: shared}
	for i := int64(1); i <= 3; i++ {
		account := fmt.Sprintf("union-meta-%d", i)
		r := &storage.Role{ID: i, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 116), 1)
		r.Set(1061, 1)
		r.Set(7001, fmt.Sprintf("旧名%d", i))
		r.Set(Key(13005, 110063), 2)
		roles[account] = r
	}
	u := &UnionRegistry{NextID: 102, Guilds: map[int64]*UnionData{101: {ID: 101, Level: 1, Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: "union-meta-1", Job: 1}, 2: {ID: 2, Account: "union-meta-2", Job: 4}}}, 102: {ID: 102, Level: 1, Leader: 3, Members: map[int64]UnionMember{3: {ID: 3, Account: "union-meta-3", Job: 1}}}}}
	_ = writePrivate(shared, "unions", u)
	names := &storage.Role{ID: 9000000000013, Account: "\x00union-meta-names", Attributes: map[string]any{}}
	roles[names.Account] = names
	return shared, roles, names
}
func TestUnionMetadataNamesCacheAndProjection(t *testing.T) {
	e := unionMetadataEngine(t)
	shared, roles, names := unionMetadataFixture(e)
	actor := roles["union-meta-1"]
	member := roles["union-meta-2"]
	if err := e.UnionRenameMember(shared, member, roles, "秦", "二", nil, names); err == nil {
		t.Fatal("nonleader changed prefix")
	}
	if err := e.UnionRenameMember(shared, actor, roles, "太长了", "一", nil, names); err == nil {
		t.Fatal("oversized prefix accepted")
	}
	if err := e.UnionRenameMember(shared, actor, roles, "秦", "一", nil, names); err != nil {
		t.Fatal(err)
	}
	if actor.Attributes["7001"] != "秦一" || Get(actor, Key(13005, 110063)) != 1 || member.Attributes["24052"] != "秦" || Get(actor, 22052) != 1 {
		t.Fatal("rename/projection failed", actor, member)
	}
	if err := e.Rename(member, "秦二"); err != nil {
		t.Fatal(err)
	}
	if err := e.ProjectUnionMetadata(shared, roles); err != nil {
		t.Fatal(err)
	}
	list, err := e.UnionSameNameList(shared, actor, roles)
	if err != nil || !reflect.DeepEqual(list, []string{"秦一", "秦二"}) || Get(member, 22052) != 2 || Get(member, 23052) != 2 {
		t.Fatal(list, err)
	}
	before, _ := json.Marshal(actor)
	if err := e.UnionRenameMember(shared, actor, roles, "秦", "一", nil, names); err == nil {
		t.Fatal("repeat rename accepted")
	}
	after, _ := json.Marshal(actor)
	if string(before) != string(after) {
		t.Fatal("refusal changed actor")
	}
	metadata, _ := unionMetadataRead(shared)
	metadata[101].Trophies = []UnionTrophy{{TrophyTid: 1, At: e.Sec() * 1000}, {TrophyTid: 2, At: (e.Sec() - 1) * 1000}}
	metadata[101].Month = 202610
	metadata[101].MonthHonor = 25
	if err := writePrivate(shared, UnionMetadataKey, metadata); err != nil {
		t.Fatal(err)
	}
	cache, err := e.UnionMetadataCache(shared, actor)
	if err != nil || len(cache.Trophies) != 2 || cache.MonthHonor != 25 {
		t.Fatal(cache, err)
	}
	e.Now = func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) }
	cache, err = e.UnionMetadataCache(shared, actor)
	if err != nil || cache.MonthHonor != 0 || len(cache.Trophies) != 2 {
		t.Fatal("month boundary", cache, err)
	}
}
func TestUnionMetadataConcurrentRenameRollbackAndReopen(t *testing.T) {
	e := unionMetadataEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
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
	shared, fixtures, names := unionMetadataFixture(e)
	prefix := fmt.Sprintf("meta-test-%d-", time.Now().UnixNano())
	remap := map[string]*storage.Role{}
	u, _ := ReadUnions(shared)
	for old, r := range fixtures {
		if r == shared || r == names {
			continue
		}
		r.Account = prefix + old
		remap[r.Account] = r
	}
	shared.Account = "\x00" + prefix + "unions"
	names.Account = "\x00" + prefix + "names"
	remap[shared.Account] = shared
	remap[names.Account] = names
	for _, g := range u.Guilds {
		for id, m := range g.Members {
			m.Account = prefix + m.Account
			g.Members[id] = m
		}
	}
	if err := writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	initial := map[string]func() *storage.Role{}
	for account, r := range remap {
		r := r
		initial[account] = func() *storage.Role {
			b, _ := json.Marshal(r)
			var copy storage.Role
			_ = json.Unmarshal(b, &copy)
			return &copy
		}
	}
	if _, err := a.TransactionMany(initial, func(map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	actorAccounts := []string{prefix + "union-meta-1", prefix + "union-meta-3"}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i, account := range actorAccounts {
		wg.Add(1)
		go func(i int, account string) {
			defer wg.Done()
			s := a
			if i == 1 {
				s = b
			}
			_, err := s.TransactionMany(initial, func(roles map[string]*storage.Role) error {
				return e.UnionRenameMember(roles[shared.Account], roles[account], roles, "汉", "同", nil, roles[names.Account])
			})
			results <- err
		}(i, account)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("duplicate-name success %d", success)
	}
	before, err := a.LoadOrCreate(shared.Account, initial[shared.Account])
	if err != nil {
		t.Fatal(err)
	}
	beforeBytes, _ := json.Marshal(before)
	sentinel := errors.New("inject multi-role failure")
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		metadata, _ := unionMetadataRead(roles[shared.Account])
		unionMetadataFor(metadata, 101).Prefix = "回"
		if err := writePrivate(roles[shared.Account], UnionMetadataKey, metadata); err != nil {
			return err
		}
		roles[actorAccounts[0]].Set(Key(13005, 110063), 999)
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	reopened, err := c.LoadOrCreate(shared.Account, initial[shared.Account])
	if err != nil {
		t.Fatal(err)
	}
	afterBytes, _ := json.Marshal(reopened)
	if string(beforeBytes) != string(afterBytes) {
		t.Fatal("multi-role rollback failed after reopen")
	}
}
