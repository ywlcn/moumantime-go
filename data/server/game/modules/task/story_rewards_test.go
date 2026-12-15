package task

import (
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestStoryRewardsAllChaptersReload(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			return storage.OpenConfig(p)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	account := fmt.Sprintf("chapter-rewards-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	ctx := &message.Context{Engine: e, Store: s, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	session := &message.Session{Account: account, Authenticated: true}
	call := func(op string, data any) {
		t.Helper()
		out, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "task", Operation: op, Data: data})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("%s failed: %v %+v", op, er, out.Response.Code)
		}
	}
	for chapter := int64(1); chapter <= 10; chapter++ {
		// Seed earned-but-unclaimed status to exercise the real claim transaction.
		// This is not a claim that all gameplay prerequisites were played manually.
		var ids []int64
		_, err = s.Transaction(account, init, func(r *storage.Role) error {
			for _, row := range cfg.Tables["ComTask"] {
				if row.N("lib") != cfg.Get("StoryChapter", chapter).N("task_lib") {
					continue
				}
				id := row.N("tid")
				ids = append(ids, id)
				r.Set(gameplay.Key(27010, id), 2)
				r.Set(gameplay.Key(28010, row.N("lib")), 1)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		call("getStoryChapterAward", chapter)
		before, err := s.LoadOrCreate(account, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			if gameplay.Get(before, gameplay.Key(27010, id)) != 3 {
				t.Fatalf("chapter %d reward %d left behind", chapter, id)
			}
		}
		coins := gameplay.Get(before, gameplay.Key(13005, 100001))
		call("getStoryChapterAward", chapter)
		raw := make([]any, len(ids))
		for i, id := range ids {
			raw[i] = id
		}
		call("comFinish", raw)
		after, er := s.LoadOrCreate(account, nil)
		if er != nil {
			t.Fatal(er)
		}
		if gameplay.Get(after, gameplay.Key(13005, 100001)) != coins {
			t.Fatal("duplicate task/chapter coins")
		}
	}
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = s
	saved, err := s.LoadOrCreate(account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 31010) != 10 {
		t.Fatal("chapter lost on reload")
	}
	for _, row := range cfg.Tables["ComTask"] {
		if row.N("lib") >= 1001 && row.N("lib") <= 1010 && gameplay.Get(saved, gameplay.Key(27010, row.N("tid"))) != 3 {
			t.Fatal("reward mark lost")
		}
	}
}
