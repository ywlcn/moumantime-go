package gameplay

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func TestTransportNoticeAtomicReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	// Restrict the real configured pools to one real high-quality specialty
	// each, so the fixture covers both native Boolean markers deterministically.
	items := map[int64]int64{}
	for _, region := range []int64{1, 7} {
		row := cfg.Get("TransportRegion", region)
		for _, raw := range row.A("specialty_list") {
			id := gameconfig.Number(raw)
			if cfg.Get("Item", id).N("quality") >= 5 {
				items[region] = id
				break
			}
		}
		if items[region] == 0 {
			t.Fatal("high quality fixture missing", region)
		}
		row["specialty_list"] = []any{items[region]}
	}
	stamp := time.Now().UnixNano() / 1000
	actor := &storage.Role{ID: stamp, Account: fmt.Sprintf("transport-notice-%d", stamp), Attributes: map[string]any{}}
	actor.Set(1061, stamp)
	actor.Set(Key(2004, 8012), 1)
	for _, region := range []int64{1, 7} {
		row := cfg.Get("TransportRegion", region)
		actor.Set(Key(13005, row.N("cost_item")), 100)
	}
	actor.Set(Key(13005, cfg.Get("TransportRegion", 1).N("extra_cost_item")), 100)
	scope, err := e.ChatScope(actor, "1005-847")
	if err != nil {
		t.Fatal(err)
	}
	makers := map[string]func() *storage.Role{actor.Account: func() *storage.Role { return actor }, scope: func() *storage.Role { return ChatInitial(scope) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			st, er = storage.OpenConfig(p)
		} else {
			st, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return st
	}
	a := open()
	defer a.Close()
	for key, maker := range makers {
		if _, err = a.LoadOrCreate(key, maker); err != nil {
			t.Fatal(err)
		}
	}
	nonce := fmt.Sprintf("%016x%032x", now.Unix(), stamp)
	forced := errors.New("forced rollback")
	draw := func(seq int64, high, abort bool) error {
		_, er := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.LimitedReceipt(rs[actor.Account], nonce, seq, "transport.draw", high, func(r *storage.Role) (any, error) { return e.Transport(r, "draw", 1, 1, high, nil, rs[scope]) })
			if er != nil {
				return er
			}
			if abort {
				return forced
			}
			return nil
		})
		return er
	}
	if err = draw(1, false, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	room, _ := a.LoadOrCreate(scope, makers[scope])
	if rows, _, er := ChatRead(room, 0); er != nil || len(rows) != 0 {
		t.Fatal("rollback broadcast", rows, er)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if er := draw(1, false, false); er != nil {
				t.Error(er)
			}
		}()
	}
	wg.Wait()
	if err = draw(2, true, false); err != nil {
		t.Fatal(err)
	}
	b := open()
	defer b.Close()
	r, err := b.LoadOrCreate(actor.Account, makers[actor.Account])
	if err != nil {
		t.Fatal(err)
	}
	st, err := e.transportState(r)
	if err != nil || st.Draws != 2 {
		t.Fatal("duplicate debit/draw", st, err)
	}
	for _, id := range items {
		if Get(r, Key(13005, id)) != 1 {
			t.Fatal("award not durable", id)
		}
	}
	room, err = b.LoadOrCreate(scope, makers[scope])
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := ChatRead(room, 0)
	if err != nil || len(rows) != 2 {
		t.Fatal("notice count", rows, err)
	}
	for i, marker := range []string{"", "1"} {
		parts := strings.Split(rows[i].Content, "|")
		region := int64(1)
		if i == 1 {
			region = 7
		}
		want := fmt.Sprintf("%d|1|%s|%d", actor.ID, marker, items[region])
		if len(parts) != 4 || rows[i].Content != want || rows[i].ContentType != 17 || rows[i].RoomID != "1005-847" {
			t.Fatal("native payload", rows[i], want)
		}
	}
	if _, err = e.ChatSend(room, r, "1005-847", "forged", 17); !IsRefusal(err) {
		t.Fatal("system room writable", err)
	}
	r.Set(1061, stamp+1)
	other, _ := e.ChatScope(r, "1005-847")
	if other == scope {
		t.Fatal("server isolation")
	}
	now = now.AddDate(0, 0, 7)
	other, _ = e.ChatScope(actor, "1005-847")
	if other == scope {
		t.Fatal("period isolation")
	}
}
