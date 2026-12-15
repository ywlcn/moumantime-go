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

func swordFixture(t *testing.T) (*Engine, *storage.Role) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 41, Account: "sword-test", Attributes: map[string]any{}, State: map[string]int64{}, Data: map[string]json.RawMessage{}}
	r.Set(Key(2004, 8031), 1)
	r.Set(1061, 1)
	if err := e.unlockMate(r, 103000); err != nil {
		t.Fatal(err)
	}
	return e, r
}
func TestCastSwordMergeDirectionsAndMaxLevel(t *testing.T) {
	var board [16]swordCell
	board[0] = swordCell{1, 2}
	board[1] = swordCell{1, 3}
	board[2] = swordCell{2, 4}
	out, score, favor := swordMove(board, 3)
	if out[0].Level != 2 || out[1].Level != 2 || score != 4 || favor != 5 || out[1].Favor != 4 {
		t.Fatal(out, score, favor)
	}
	out, score, _ = swordMove(board, 4)
	if out[15].Level != 0 || out[3].Level != 2 || out[2].Level != 2 || score != 4 {
		t.Fatal(out)
	}
	var full [16]swordCell
	for i := range full {
		full[i] = swordCell{11, 0}
	}
	if !swordDead(&swordEntity{Paint: full}) {
		t.Fatal("max level merged")
	}
}
func TestCastSwordRealMovesReceiptsRefusalAndSettlement(t *testing.T) {
	e, r := swordFixture(t)
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	seq := int64(0)
	call := func(op string, args gameconfig.Row) (any, error) {
		seq++
		return e.LimitedReceipt(r, nonce, seq, op, args, func(role *storage.Role) (any, error) { return e.CastSword(role, op, args) })
	}
	if _, err := call("selectMate", gameconfig.Row{"mateId": int64(103000)}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("start", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.Grant(r, NewAward(), 129004, 20); err != nil {
		t.Fatal(err)
	}
	st, _ := e.swordState(r)
	var dir int64
	for d := int64(1); d <= 4; d++ {
		b, _, _ := swordMove(st.Entity.Paint, d)
		if b != st.Entity.Paint {
			dir = d
			break
		}
	}
	args := gameconfig.Row{"direction": dir}
	if _, err := call("move", args); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 16; i++ {
		if _, err := e.LimitedReceipt(r, nonce, seq, "move", args, func(role *storage.Role) (any, error) { return e.CastSword(role, "move", args) }); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, Key(13005, 129004)) != 19 {
		t.Fatal("replay debit")
	}
	before, _ := json.Marshal(r)
	if _, err := call("move", gameconfig.Row{"direction": int64(99)}); err == nil {
		t.Fatal("invalid direction")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal changed role")
	}
	if _, err := call("gameEnd", nil); err == nil {
		t.Fatal("premature end")
	}
	st, _ = e.swordState(r)
	for i := range st.Entity.Paint {
		st.Entity.Paint[i] = swordCell{11, 0}
	}
	writePrivate(r, "cast-sword:v1", st)
	if _, err := call("gameEnd", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := call("settle", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := call("settle", nil); err == nil {
		t.Fatal("repeat settle")
	}
}

func TestCastSwordOriginalConsumerFixture(t *testing.T) {
	e, r := swordFixture(t)
	e.CastSword(r, "selectMate", gameconfig.Row{"mateId": int64(103000)})
	e.CastSword(r, "start", nil)
	if err := e.Grant(r, NewAward(), 129004, 40); err != nil {
		t.Fatal(err)
	}
	frames := []any{}
	for turn := 0; turn < 30; turn++ {
		st, _ := e.swordState(r)
		before, _ := json.Marshal(st.Entity)
		var dir int64
		for d := int64(1); d <= 4; d++ {
			b, _, _ := swordMove(st.Entity.Paint, d)
			if b != st.Entity.Paint {
				dir = d
				break
			}
		}
		if dir == 0 {
			break
		}
		out, err := e.CastSword(r, "move", gameconfig.Row{"direction": dir})
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, map[string]any{"before": json.RawMessage(before), "direction": dir, "result": out})
	}
	if len(frames) < 5 {
		t.Fatal("fixture moves", len(frames))
	}
	detail, err := e.GenericActivityDetail(r, 839)
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("CAST_SWORD_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(map[string]any{"frames": frames, "detail": detail})
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCastSwordConcurrentRollbackReopen(t *testing.T) {
	e, r := swordFixture(t)
	runID := time.Now().UnixNano()
	r.Account = fmt.Sprint("cast-sword-c-", runID)
	r.ID = runID%1000000000 + 10000
	r.Set(1061, r.ID)
	e.CastSword(r, "selectMate", gameconfig.Row{"mateId": int64(103000)})
	e.CastSword(r, "start", nil)
	if err := e.Grant(r, NewAward(), 129004, 20); err != nil {
		t.Fatal(err)
	}
	st, _ := e.swordState(r)
	dir := int64(0)
	for d := int64(1); d <= 4; d++ {
		board, _, _ := swordMove(st.Entity.Paint, d)
		if board != st.Entity.Paint {
			dir = d
			break
		}
	}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	args := gameconfig.Row{"direction": dir}
	if err := e.Grant(r, NewAward(), 101000, 10); err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(r)
	init := func() *storage.Role { var c storage.Role; json.Unmarshal(snapshot, &c); return &c }
	path := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
			s, err = storage.OpenConfig(config)
		} else {
			s, err = storage.New(path)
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
	if _, err := a.Transaction(r.Account, init, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	abort := errors.New("rollback")
	operation := func(role *storage.Role) error {
		_, err := e.LimitedReceipt(role, nonce, 1, "castSword.move", args, func(c *storage.Role) (any, error) { return e.CastSword(c, "move", args) })
		return err
	}
	if _, err := a.Transaction(r.Account, init, func(role *storage.Role) error {
		if err := operation(role); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	saved, _ := a.LoadOrCreate(r.Account, init)
	if Get(saved, Key(13005, 129004)) != 20 {
		t.Fatal("rollback debit")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		store := a
		if i%2 == 1 {
			store = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); _, err := store.Transaction(r.Account, init, operation); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	purchase := func(role *storage.Role) error {
		args := map[string]any{"mallId": int64(2), "count": int64(1)}
		_, err := e.LimitedReceipt(role, nonce, 2, "activity.buyMall", args, func(c *storage.Role) (any, error) { return e.GenericActivityCommand(c, 839, "buyMall", args) })
		return err
	}
	if _, err := a.Transaction(r.Account, init, func(role *storage.Role) error {
		if err := purchase(role); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	saved, _ = a.LoadOrCreate(r.Account, init)
	if Get(saved, Key(13005, 101000)) != 10 || Get(saved, Key(13005, 129001)) != 0 {
		t.Fatal("purchase rollback")
	}
	errs = make(chan error, 16)
	for i := 0; i < 16; i++ {
		store := a
		if i%2 == 1 {
			store = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); _, err := store.Transaction(r.Account, init, purchase); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(r.Account, init)
	if err != nil || Get(saved, Key(13005, 129004)) != 19 {
		t.Fatal("reopen debit", err)
	}
	st, _ = e.swordState(saved)
	if Get(saved, Key(13005, 101000)) != 5 || Get(saved, Key(13005, 129001)) != 1 {
		t.Fatal("duplicate purchase or lost grant")
	}
	if st.Entity.Step != 1 {
		t.Fatal("duplicate move")
	}
	if _, err = c.Transaction(r.Account, init, purchase); err != nil {
		t.Fatal("durable receipt", err)
	}
	t.Log("dual-store 16 partial-balance retries: one move+debit, injected rollback and third-store reopen passed")
}

func TestCastSwordClaimAndWeekReset(t *testing.T) {
	e, r := swordFixture(t)
	e.CastSword(r, "selectMate", gameconfig.Row{"mateId": int64(103000)})
	e.CastSword(r, "start", nil)
	e.Grant(r, NewAward(), 129004, 40)
	for i := 0; i < 30 && Get(r, 10331) == 0; i++ {
		st, _ := e.swordState(r)
		for d := int64(1); d <= 4; d++ {
			b, _, _ := swordMove(st.Entity.Paint, d)
			if b != st.Entity.Paint {
				if _, err := e.CastSword(r, "move", gameconfig.Row{"direction": d}); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
	}
	if Get(r, 10331) == 0 {
		t.Fatal("no real level2 merge")
	}
	if err := e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	before := Get(r, Key(13005, 101000))
	if _, err := e.GenericActivityClaim(r, 839, []int64{1}, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != before+5 {
		t.Fatal("achievement grant")
	}
	if _, err := e.GenericActivityClaim(r, 839, []int64{1}, false); err == nil {
		t.Fatal("repeat claim")
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }
	if err := e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10331) != 0 || Get(r, 5331) != 0 {
		t.Fatal("weekly state leaked")
	}
	if _, err := e.GenericActivityClaim(r, 839, []int64{1}, false); err == nil {
		t.Fatal("old merge claims nextweek")
	}
}

func TestCastSwordLocalMallEconomy(t *testing.T) {
	e, r := swordFixture(t)
	if _, err := e.GenericActivityCommand(r, 839, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 129004)) != 30 {
		t.Fatal("daily energy")
	}
	if _, err := e.GenericActivityCommand(r, 839, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err == nil {
		t.Fatal("daily replay")
	}
	if err := e.Grant(r, NewAward(), 101000, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityCommand(r, 839, "buyMall", map[string]any{"mallId": int64(2), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 129001)) != 1 || Get(r, Key(13005, 101000)) != 25 {
		t.Fatal("tool economic debit")
	}
	if _, err := e.GenericActivityCommand(r, 839, "buyMall", map[string]any{"mallId": int64(5), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 5 {
		t.Fatal("currency fund debit")
	}
}
