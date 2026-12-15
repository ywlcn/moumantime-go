package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
	"shiguang/gateway"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMajorKissAtomicWeekAndMigration(t *testing.T) {
	f := newMajorFixture(t)
	if f.call(f.ra, 0, "kiss", nil).Response.Code == nil {
		t.Fatal("empty board accepted")
	}
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(1, 0)))
	read := func(i int) *storage.Role {
		r, e := f.a.LoadOrCreate(f.actors[i].Account, func() *storage.Role { return nil })
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	before := gameplay.Get(read(1), gameplay.Key(13005, 101000))
	// Invalid fields and stale occupant identities cannot create a receipt or reward.
	{
		unchanged := func(call func() message.Result) {
			t.Helper()
			before, _ := json.Marshal(read(1))
			if call().Response.Code == nil {
				t.Fatal("invalid kiss accepted")
			}
			after, _ := json.Marshal(read(1))
			if string(before) != string(after) {
				t.Fatal("refusal changed actor")
			}
		}
		unchanged(func() message.Result { return f.call(f.ra, 1, "kiss", map[string]any{"target": 1}) })
		unchanged(func() message.Result { return f.call(f.ra, 1, "kiss", []any{1}) })
		_, err := f.a.Transaction(f.actors[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error { r.Set(1061, 2); return nil })
		if err != nil {
			t.Fatal(err)
		}
		unchanged(func() message.Result { return f.call(f.ra, 1, "kiss", nil) })
		_, err = f.a.Transaction(f.actors[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error { r.Set(1061, 1); r.ID++; return nil })
		if err != nil {
			t.Fatal(err)
		}
		unchanged(func() message.Result { return f.call(f.ra, 1, "kiss", nil) })
		_, err = f.a.Transaction(f.actors[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error { r.ID = f.actors[0].ID; return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan message.Result, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := f.ra
			if i%2 == 1 {
				reg = f.rb
			}
			results <- f.call(reg, 1, "kiss", nil)
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for r := range results {
		if r.Response.Code == nil {
			wins++
			a := majorOK(t, r)["awardData"].(*gameplay.Award)
			if len(a.Counts) != 1 || a.Counts[0] != 50 {
				t.Fatal(a)
			}
		}
	}
	if wins != 1 || gameplay.Get(read(1), gameplay.Key(13005, 101000)) != before+50 || gameplay.Get(read(1), 6158) != 1 {
		t.Fatal("claim invariant", wins)
	}
	if f.call(f.reopen(), 1, "kiss", nil).Response.Code == nil {
		t.Fatal("reopen duplicate")
	}
	if f.call(f.ra, 3, "kiss", nil).Response.Code == nil {
		t.Fatal("cross-server actor awarded")
	}
	if f.call(f.ra, 2, "kiss", map[string]any{"target": 1}).Response.Code == nil {
		t.Fatal("untrusted fields accepted")
	}
	// A callback failure after granting rolls back both currency and the receipt.
	before2 := read(2)
	beforeRaw, _ := json.Marshal(before2)
	_, err := f.a.TransactionMany(map[string]func() *storage.Role{f.world: func() *storage.Role { return nil }, f.actors[0].Account: func() *storage.Role { return nil }, f.actors[2].Account: func() *storage.Role { return nil }}, func(rs map[string]*storage.Role) error {
		_, e := f.e.MajorPowersEntry(rs[f.world], rs[f.actors[2].Account], map[int64]*storage.Role{f.actors[0].ID: rs[f.actors[0].Account], f.actors[2].ID: rs[f.actors[2].Account]}, "kiss", 0, 0)
		if e != nil {
			return e
		}
		return fmt.Errorf("forced rollback")
	})
	afterRaw, _ := json.Marshal(read(2))
	if err == nil || string(beforeRaw) != string(afterRaw) {
		t.Fatal("rollback failed", err)
	}
	majorOK(t, f.call(f.ra, 2, "kiss", nil))
	f.now = time.Date(2026, 10, 25, 23, 59, 59, 0, time.FixedZone("server", 28800))
	if f.call(f.ra, 1, "kiss", nil).Response.Code == nil {
		t.Fatal("early week reset")
	}
	f.now = f.now.Add(time.Second)
	_, err = f.a.Transaction(f.actors[1].Account, func() *storage.Role { return nil }, f.e.MajorKissProject)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(read(1), 6158) != 0 {
		t.Fatal("week UI flag not reset")
	}
	majorOK(t, f.call(f.reopen(), 1, "kiss", nil))
	if gameplay.Get(read(1), gameplay.Key(13005, 101000)) != before+100 {
		t.Fatal("new week amount")
	}
	// Old saves with only the DT flag adopt one durable current-week receipt.
	_, err = f.a.Transaction(f.actors[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error { r.Set(6158, true); return f.e.MajorKissProject(r) })
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.ra, 0, "kiss", nil).Response.Code == nil {
		t.Fatal("legacy flag replayed")
	}
	f.now = f.now.Add(7 * 24 * time.Hour)
	_, err = f.a.Transaction(f.actors[0].Account, func() *storage.Role { return nil }, f.e.MajorKissProject)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(read(0), 6158) != 0 {
		t.Fatal("legacy adoption repeated")
	}
	majorOK(t, f.call(f.ra, 0, "kiss", nil))
}

func TestMajorKissWireRefusalSurvives(t *testing.T) {
	f := newMajorFixture(t)
	reg := f.ra
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Account = f.actors[1].Account
		s.RoleID = f.actors[1].ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	frames := []string{}
	call := func(seq int64, mod, op string, data any) map[string]any {
		t.Helper()
		b, e := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if e != nil {
			t.Fatal(e)
		}
		if e = ws.WriteMessage(websocket.BinaryMessage, b); e != nil {
			t.Fatal(e)
		}
		ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, b, e = ws.ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		frames = append(frames, base64.StdEncoding.EncodeToString(b))
		var out map[string]any
		if e = msgpack.Unmarshal(b, &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	call(1, "user", "login", nil)
	if call(2, "majorPowers", "kiss", nil)["code"] == nil {
		t.Fatal("no seats accepted")
	}
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(1, 0)))
	if call(3, "majorPowers", "kiss", nil)["code"] != nil {
		t.Fatal("claim failed")
	}
	if call(4, "majorPowers", "kiss", nil)["code"] == nil {
		t.Fatal("repeat accepted")
	}
	if call(5, "majorPowers", "load", majorLoad(nil))["code"] != nil {
		t.Fatal("refusal broke connection")
	}
	if p := os.Getenv("MAJOR_KISS_WIRE_OUT"); p != "" {
		b, _ := json.Marshal(frames)
		if err = os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
