package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

// This verifies the recovered gameplay chain through real dispatch and atomic storage.
// It does not replace the separate visual tutorial acceptance test.
func TestStarterProgressionAndRewardPersistence(t *testing.T) {
	c, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
		s, err = storage.OpenConfig(file)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer s.Close()
	account := fmt.Sprintf("progression-test-%d", time.Now().UnixNano())
	now := time.Now()
	engine := &gameplay.Engine{Config: c, Now: func() time.Time { return now }}
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: engine}
	m := game.New(ctx)
	session := &message.Session{Account: account, Authenticated: true}
	initial := func() *storage.Role { return user.Initial(account) }
	_, err = s.Transaction(account, initial, engine.Sync)
	if err != nil {
		t.Fatal(err)
	}
	r0, err := s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2, 3, 4} {
		if gameplay.Get(r0, gameplay.Key(1019, id)) != 1 {
			t.Fatal("starter person missing age/spine lookup")
		}
	}
	seq := int64(0)
	call := func(mod, op string, data any, wantOK bool) message.Result {
		t.Helper()
		seq++
		result, e := m.Registry.Dispatch(session, proto.Request{Sequence: seq, Module: mod, Operation: op, Data: data})
		if e != nil {
			t.Fatal(e)
		}
		if (result.Response.Code == nil) != wantOK {
			t.Fatalf("%s.%s: code=%v", mod, op, result.Response.Code)
		}
		return result
	}
	obj := func(id int64) map[string]any { return map[string]any{"tid": id} }
	load := func() *storage.Role {
		t.Helper()
		r, e := s.LoadOrCreate(account, initial)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	// Locked rewards and illegal state jumps cannot change inventory.
	call("task", "comFinish", []any{int64(10101)}, false)
	call("mapEvent", "triggerNode", obj(15), true)
	call("role", "updateDt", []any{int64(106010), int64(4)}, false)
	call("role", "updateDt", []any{int64(106010), int64(2)}, true)
	call("role", "updateDt", []any{int64(106010), int64(3)}, false)
	call("build", "collect", map[string]any{"buildTidL": []any{int64(102)}, "clickCountL": []any{int64(5)}}, true)
	call("role", "updateDt", []any{int64(106010), int64(3)}, true)
	call("role", "updateDt", []any{int64(106010), int64(4)}, true)
	call("task", "finishGuide", map[string]any{"guides": []any{int64(1004)}}, true)
	call("tech", "research", obj(101), true)
	call("tech", "finish", nil, false)
	now = now.Add(3 * time.Second)
	call("tech", "finish", nil, true)
	call("build", "collect", map[string]any{"buildTidL": []any{int64(101)}, "clickCountL": []any{int64(5)}}, true)
	call("build", "buildUnlock", map[string]any{"buildTid": int64(301)}, true)
	call("mapEvent", "triggerNode", obj(17), true)
	// gainAward can arrive before the client's batched state=4 write.
	eventReward := call("mapEvent", "gainAward", obj(14), true).Response.Data.(*gameplay.Award)
	if len(eventReward.IDs) != 1 || eventReward.IDs[0] != gameplay.Key(13005, 100000) || eventReward.Counts[0] != 4 {
		t.Fatal("client ItemGet requires attribute IDs")
	}
	call("task", "finishGuide", map[string]any{"guides": []any{int64(1027)}}, true)
	call("role", "updateDt", []any{gameplay.Key(6010, 14), int64(4)}, true)
	call("mapEvent", "gainAward", obj(14), true)
	if n := gameplay.Get(load(), gameplay.Key(13005, 100000)); n != 4 {
		t.Fatalf("event awarded twice: %d", n)
	}
	call("task", "finishGuide", map[string]any{"guides": []any{int64(1006)}}, true)
	call("build", "summonPeople", map[string]any{"count": int64(6)}, true)
	before := gameplay.Get(load(), gameplay.Key(13005, 100002))
	// Parallel duplicate claims must issue the configured reward once.
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, e := m.Registry.Dispatch(&message.Session{Account: account, Authenticated: true}, proto.Request{Sequence: 999, Module: "task", Operation: "comFinish", Data: []any{int64(10101)}})
			if e == nil && res.Response.Code != nil {
				e = fmt.Errorf("claim refused: %v", res.Response.Code)
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	r := load()
	if gameplay.Get(r, gameplay.Key(13005, 100002)) != before+10 || gameplay.Get(r, gameplay.Key(27010, 10101)) != 3 {
		t.Fatal("reward was not exactly once")
	}
	// A mixed batch must roll back an otherwise eligible reward when any member is invalid.
	now = now.Add(10 * time.Second)
	call("build", "collect", map[string]any{"buildTidL": []any{int64(102)}, "clickCountL": []any{int64(10)}}, true)
	land := gameplay.Get(load(), gameplay.Key(13005, 110005))
	call("task", "comFinish", []any{int64(10102), int64(9999999)}, false)
	if gameplay.Get(load(), gameplay.Key(13005, 110005)) != land {
		t.Fatal("partial batch committed")
	}
	call("task", "comFinish", []any{int64(10102)}, true)
	// Complete chapter one through actual recruitment, research and construction costs.
	call("build", "summonPeople", map[string]any{"count": int64(5)}, true)
	call("task", "comFinish", []any{int64(10103)}, true)
	call("task", "comFinish", []any{int64(10104)}, true)
	call("build", "summonPeople", map[string]any{"count": int64(5)}, true)
	call("task", "comFinish", []any{int64(10105)}, true)
	call("leader", "levelUp", nil, true)
	owned := gameplay.Get(load(), gameplay.Key(13005, 100021))
	call("build", "buildLvUp", map[string]any{"buildTid": int64(301)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 100021)) != owned {
		t.Fatal("building consumed owned territory")
	}
	call("build", "summonPeople", map[string]any{"count": int64(10)}, true)
	call("task", "comFinish", []any{int64(10106), int64(10107)}, true)
	call("tech", "research", obj(102), true)
	now = now.Add(4 * time.Second)
	call("tech", "finish", nil, true)
	call("task", "comFinish", []any{int64(10108)}, true)
	call("build", "summonPeople", map[string]any{"count": int64(20)}, true)
	call("task", "comFinish", []any{int64(10109)}, true)
	chapter := call("task", "getStoryChapterAward", int64(1), true).Response.Data.(*gameplay.Award)
	if len(chapter.IDs) != 3 || chapter.IDs[0] != gameplay.Key(13005, 110021) {
		t.Fatal("wrong chapter award")
	}
	duplicate := call("task", "getStoryChapterAward", int64(1), true).Response.Data.(*gameplay.Award)
	if len(duplicate.IDs) != 0 {
		t.Fatal("chapter reward repeated")
	}
	finalLand := gameplay.Get(load(), gameplay.Key(13005, 110005))
	var reopened *storage.Store
	if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
		reopened, err = storage.OpenConfig(file)
	} else {
		reopened, err = storage.New(dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(11010, 1006)) != 1 || gameplay.Get(r, gameplay.Key(27010, 10102)) != 3 || gameplay.Get(r, gameplay.Key(13005, 110005)) != finalLand || gameplay.Get(r, 31010) != 1 {
		t.Fatal("progress/reward lost after reopening storage")
	}
}
