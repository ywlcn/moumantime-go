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

func cnFixture(t *testing.T) (*Engine, *storage.Role) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 1, Account: "cn-chess", Attributes: map[string]any{}}
	r.Set(Key(2004, 5921), 1)
	r.Set(1061, 1)
	for id, n := range map[int64]int64{101000: 100, 156000: 10, 156001: 10} {
		if err := e.Grant(r, NewAward(), id, n); err != nil {
			t.Fatal(err)
		}
	}
	return e, r
}
func cnMove(x, y int64, power bool) gameconfig.Row {
	return gameconfig.Row{"x": x, "y": y, "isPowerOn": power}
}
func TestChineseChessRealMovementDeathRevivalPractice(t *testing.T) {
	e, r := cnFixture(t)
	call := func(op string, a gameconfig.Row) any {
		v, err := e.ChineseChess(r, op, a)
		if err != nil {
			t.Fatal(op, err)
		}
		return v
	}
	call("enter", nil)
	if _, err := e.ChineseChess(r, "move", cnMove(4, 6, false)); !IsRefusal(err) {
		t.Fatal("rook jumped blocker")
	}
	call("move", cnMove(4, 7, false))
	call("move", cnMove(1, 7, false))
	v := call("move", cnMove(1, 1, false)).(map[string]any)
	if v["gameStatus"] != int64(1) {
		t.Fatal("enemy geometry did not kill", v)
	}
	s, _ := e.cnState(r)
	coin := Get(r, Key(13005, 101000))
	call("operate", gameconfig.Row{"type": int64(1), "gameNo": s.Game.No})
	if Get(r, Key(13005, 101000)) != coin-5 {
		t.Fatal("revival not charged")
	}
	s, _ = e.cnState(r)
	if s.Game.Status != 0 || s.Game.Score != 30 {
		t.Fatal("revival killer score")
	}
	settle := gameconfig.Row{"type": int64(0), "gameNo": s.Game.No}
	call("operate", settle)
	coin = Get(r, Key(13005, 101000))
	call("operate", settle)
	if Get(r, Key(13005, 101000)) != coin {
		t.Fatal("settle twice")
	}
	hp := Get(r, 5170)
	call("enterPractice", nil)
	call("movePractice", cnMove(4, 6, true))
	s, _ = e.cnState(r)
	call("operatePractice", gameconfig.Row{"type": int64(0), "gameNo": s.Practice.No})
	if Get(r, 5170) != hp || Get(r, Key(13005, 156001)) != 10 || Get(r, Key(13005, 101000)) != coin {
		t.Fatal("practice altered assets")
	}
	call("operate", gameconfig.Row{"type": int64(2), "skinId": int64(1)})
	if Get(r, Key(13005, 101000)) != coin-10 {
		t.Fatal("skin charge")
	}
}
func TestChineseChessOriginalGeometryAndWire(t *testing.T) {
	e, r := cnFixture(t)
	entry, err := e.ChineseChess(r, "enter", nil)
	if err != nil {
		t.Fatal(err)
	}
	move, err := e.ChineseChess(r, "move", cnMove(4, 6, true))
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 156001)) != 9 {
		t.Fatal("skill debit")
	}
	geometry := []any{}
	for id := int64(1001); id <= 1007; id++ {
		p := cnPiece{4, 4, 1, id}
		for _, block := range []bool{false, true} {
			pieces := []cnPiece{p}
			if block {
				pieces = append(pieces, cnPiece{4, 5, 2, 1001}, cnPiece{5, 4, 3, 1001})
			}
			for x := int64(0); x < 9; x++ {
				for y := int64(0); y < 10; y++ {
					if x == 4 && y == 4 {
						continue
					}
					geometry = append(geometry, map[string]any{"piece": p, "pieces": pieces, "x": x, "y": y, "attack": cnAttack(p, x, y, pieces)})
				}
			}
		}
	}
	detail, err := e.GenericActivityDetail(r, 840)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := e.ChineseChessData(r)
	if out := os.Getenv("CHESS_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(map[string]any{"enter": entry, "move": move, "detail": detail, "data": data, "geometry": geometry})
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{Key(1170, 1001), 2170, 3170} {
		v := int64(1)
		if id == 2170 {
			v = 840
		}
		if err = e.ChineseChessUISetting(r, id, v); err != nil {
			t.Fatal(err)
		}
	}
	if e.ChineseChessUISetting(r, 5170, 999) == nil {
		t.Fatal("client hp accepted")
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }
	if err = e.ChineseChessProject(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 8170) != 2 || Get(r, 5170) != 3 {
		t.Fatal("weekly reset")
	}
}
func TestChineseChessConcurrentPaidEntrySettlementRollbackReopen(t *testing.T) {
	e, r := cnFixture(t)
	for i := 0; i < 3; i++ {
		e.ChineseChess(r, "enter", nil)
		s, _ := e.cnState(r)
		e.ChineseChess(r, "operate", gameconfig.Row{"type": int64(0), "gameNo": s.Game.No})
	}
	run := time.Now().UnixNano()
	r.Account = fmt.Sprint("cnchess-c-", run)
	r.ID = run%1000000000 + 10000
	raw, _ := json.Marshal(r)
	initial := func() *storage.Role { var c storage.Role; json.Unmarshal(raw, &c); return &c }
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
			t.Fatal("storage open failed")
		}
		return s
	}
	one := open()
	defer one.Close()
	two := one
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		two = open()
		defer two.Close()
	}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	parallel := func(seq int64, op string, args gameconfig.Row) {
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := one
				if i%2 == 1 {
					s = two
				}
				_, er := s.Transaction(r.Account, initial, func(c *storage.Role) error {
					_, er := e.LimitedReceipt(c, nonce, seq, op, args, func(p *storage.Role) (any, error) { return e.ChineseChess(p, op, args) })
					return er
				})
				errs <- er
			}(i)
		}
		wg.Wait()
		close(errs)
		for er := range errs {
			if er != nil {
				t.Fatal(er)
			}
		}
	}
	parallel(1, "enter", nil)
	saved, err := one.LoadOrCreate(r.Account, initial)
	if err != nil || Get(saved, Key(13005, 156000)) != 9 {
		t.Fatal("entry replay", err)
	}
	_, err = one.Transaction(r.Account, initial, func(c *storage.Role) error { _, er := e.ChineseChess(c, "move", cnMove(4, 7, false)); return er })
	if err != nil {
		t.Fatal(err)
	}
	saved, _ = one.LoadOrCreate(r.Account, initial)
	s, _ := e.cnState(saved)
	coin := Get(saved, Key(13005, 101000))
	args := gameconfig.Row{"type": int64(0), "gameNo": s.Game.No}
	parallel(2, "operate", args)
	saved, _ = one.LoadOrCreate(r.Account, initial)
	if Get(saved, Key(13005, 101000)) != coin+1 {
		t.Fatal("settlement replay")
	}
	before, _ := json.Marshal(saved)
	_, err = one.Transaction(r.Account, initial, func(c *storage.Role) error {
		if _, er := e.ChineseChess(c, "enter", nil); er != nil {
			return er
		}
		return errors.New("abort")
	})
	if err == nil {
		t.Fatal("abort")
	}
	third := open()
	defer third.Close()
	saved, err = third.Transaction(r.Account, initial, func(c *storage.Role) error {
		_, er := e.LimitedReceipt(c, nonce, 2, "operate", args, func(p *storage.Role) (any, error) { return e.ChineseChess(p, "operate", args) })
		return er
	})
	after, _ := json.Marshal(saved)
	if err != nil || string(before) != string(after) {
		t.Fatal("rollback/reopen", err)
	}
	t.Log("real paid entry and captured-piece settlement:16 dualStore retries each, rollback and thirdStore replay passed")
}
