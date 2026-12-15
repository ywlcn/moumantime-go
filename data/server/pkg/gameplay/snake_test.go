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

func snakeFixture(t *testing.T) (*Engine, *storage.Role, *int64) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC).Unix()
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := &storage.Role{ID: 42, Account: "snake-test", Attributes: map[string]any{}, State: map[string]int64{}, Data: map[string]json.RawMessage{}}
	r.Set(Key(2004, 5204), 1)
	r.Set(1061, 1)
	if err := e.Grant(r, NewAward(), 129004, 10); err != nil {
		t.Fatal(err)
	}
	return e, r, &now
}
func snakeResult(st *snakeState) gameconfig.Row {
	return gameconfig.Row{"chapter": st.Chapter, "token": st.Token, "result": int64(1), "processInfo": map[string]any{"direction": int64(1), "curGroupValue": int64(1), "reviveGot": int64(0), "helmetGot": int64(0), "reviveUse": int64(0), "helmetUse": int64(0)}}
}
func TestSnakeTokensRealClearSweepAndEvolution(t *testing.T) {
	e, r, now := snakeFixture(t)
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	seq := int64(0)
	call := func(op string, args gameconfig.Row) (any, error) {
		seq++
		return e.LimitedReceipt(r, nonce, seq, op, args, func(c *storage.Role) (any, error) { return e.Snake(c, op, args) })
	}
	if _, err := call("enterPanel", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := call("playStart", gameconfig.Row{"chapter": int64(1)}); err != nil {
		t.Fatal(err)
	}
	st, _ := e.snakeState(r)
	result := snakeResult(st)
	if _, err := call("playResult", result); err == nil {
		t.Fatal("instant pass")
	}
	*now++
	if _, err := call("playResult", result); err != nil {
		t.Fatal(err)
	}
	if Get(r, 1140) != 2 || Get(r, 11140) != 1 || Get(r, Key(13005, 129004)) != 8 {
		t.Fatal("clear/next energy")
	}
	for i := 0; i < 16; i++ {
		if _, err := e.LimitedReceipt(r, nonce, seq, "playResult", result, func(c *storage.Role) (any, error) { return e.Snake(c, "playResult", result) }); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, Key(13005, 129004)) != 8 {
		t.Fatal("replay debit")
	}
	if _, err := call("playResult", result); err == nil {
		t.Fatal("stale token/chapter")
	}
	if _, err := call("sweep", gameconfig.Row{"chapter": int64(5)}); err == nil {
		t.Fatal("unearned sweep")
	}
	st, _ = e.snakeState(r)
	*now++
	if _, err := call("playResult", snakeResult(st)); err != nil {
		t.Fatal(err)
	}
	if _, err := call("playRestart", gameconfig.Row{"chapter": int64(3)}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("sweep", gameconfig.Row{"chapter": int64(2)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, 1140) != 2 || Get(r, 3140) != 0 {
		t.Fatal("sweep state")
	}
	if _, err := call("playNextChapter", gameconfig.Row{"chapter": int64(2)}); err == nil {
		t.Fatal(err)
	}
	before := Get(r, Key(13005, 101000))
	if _, err := call("getEvolutionReward", gameconfig.Row{"tid": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != before+5 {
		t.Fatal("evolution award")
	}
	if _, err := call("getEvolutionReward", gameconfig.Row{"tid": int64(1)}); err == nil {
		t.Fatal("repeat claim")
	}
	if _, err := call("getEvolutionReward", gameconfig.Row{"tid": int64(2)}); err == nil {
		t.Fatal("unearned evolution")
	}
	*now += 7 * 86400
	if err := e.SnakeProject(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 11140) != 0 || Get(r, Key(15140, 1)) != 0 {
		t.Fatal("weekly reset")
	}
}
func TestSnakePauseConsumesActualHelmetAndDeathRevive(t *testing.T) {
	e, r, now := snakeFixture(t)
	e.Snake(r, "playStart", gameconfig.Row{"chapter": int64(1)})
	e.Grant(r, NewAward(), 129001, 2)
	e.Grant(r, NewAward(), 129002, 1)
	st, _ := e.snakeState(r)
	args := snakeResult(st)
	args["playInfo"] = map[string]any{"direction": int64(0), "curGroupValue": int64(0), "reviveGot": int64(0), "helmetGot": int64(0), "reviveUse": int64(0), "helmetUse": int64(2)}
	if _, err := e.Snake(r, "playPause", args); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 129001)) != 0 {
		t.Fatal("free helmet pause")
	}
	*now++
	args["result"] = int64(0)
	if _, err := e.Snake(r, "playResult", args); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3140) != 2 {
		t.Fatal("death")
	}
	if _, err := e.Snake(r, "playRevive", gameconfig.Row{"chapter": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3140) != 0 || Get(r, Key(13005, 129002)) != 0 {
		t.Fatal("revive spend")
	}
}

func TestSnakeOriginalConsumerFixture(t *testing.T) {
	e, r, now := snakeFixture(t)
	if _, err := e.Snake(r, "enterPanel", nil); err != nil {
		t.Fatal(err)
	}
	detail, err := e.GenericActivityDetail(r, 837)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r.Attributes)
	e.Snake(r, "playStart", gameconfig.Row{"chapter": int64(1)})
	st, _ := e.snakeState(r)
	*now++
	if _, err = e.Snake(r, "playResult", snakeResult(st)); err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("SNAKE_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(map[string]any{"detail": detail, "before": json.RawMessage(before), "after": r.Attributes})
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSnakeConcurrentAwardDebitRollbackReopen(t *testing.T) {
	e, r, now := snakeFixture(t)
	e.Snake(r, "playStart", gameconfig.Row{"chapter": int64(1)})
	st, _ := e.snakeState(r)
	args := snakeResult(st)
	*now++
	runID := time.Now().UnixNano()
	r.Account = fmt.Sprint("snake-c-", runID)
	r.ID = runID%1000000000 + 10000
	r.Set(1061, r.ID)
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	raw, _ := json.Marshal(r)
	initial := func() *storage.Role { var c storage.Role; json.Unmarshal(raw, &c); return &c }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
			s, err = storage.OpenConfig(config)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal("storage open")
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
	if _, err := a.Transaction(r.Account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	race := func(op string, seq int64, args gameconfig.Row) {
		t.Helper()
		action := func(role *storage.Role) error {
			_, err := e.LimitedReceipt(role, nonce, seq, op, args, func(c *storage.Role) (any, error) { return e.Snake(c, op, args) })
			return err
		}
		before, _ := a.LoadOrCreate(r.Account, initial)
		pre, _ := json.Marshal(before)
		abort := errors.New("rollback")
		if _, err := a.Transaction(r.Account, initial, func(role *storage.Role) error {
			if err := action(role); err != nil {
				return err
			}
			return abort
		}); !errors.Is(err, abort) {
			t.Fatal(err)
		}
		after, _ := a.LoadOrCreate(r.Account, initial)
		post, _ := json.Marshal(after)
		if string(pre) != string(post) {
			t.Fatal("rollback leak")
		}
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		for i := 0; i < 16; i++ {
			store := a
			if i%2 == 1 {
				store = b
			}
			wg.Add(1)
			go func() { defer wg.Done(); _, err := store.Transaction(r.Account, initial, action); errs <- err }()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	race("playResult", 1, args)
	race("getEvolutionReward", 2, gameconfig.Row{"tid": int64(1)})
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(r.Account, initial)
	if err != nil || Get(saved, 1140) != 2 || Get(saved, 11140) != 1 || Get(saved, Key(13005, 129004)) != 8 || Get(saved, Key(13005, 101000)) != 5 || Get(saved, Key(15140, 1)) != 1 {
		t.Fatal("reopen state", err)
	}
	if _, err = c.Transaction(r.Account, initial, func(role *storage.Role) error {
		_, er := e.LimitedReceipt(role, nonce, 2, "getEvolutionReward", gameconfig.Row{"tid": int64(1)}, func(clone *storage.Role) (any, error) {
			return e.Snake(clone, "getEvolutionReward", gameconfig.Row{"tid": int64(1)})
		})
		return er
	}); err != nil {
		t.Fatal("receipt reopen", err)
	}
	t.Log("real bounded clear->next chapter debit and evolution Grant:16 dualStore retries each, rollback and third-store reopen passed")
}
