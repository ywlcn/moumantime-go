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
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

type wonderFixture struct {
	t       *testing.T
	store   *storage.Store
	reg     *message.Registry
	e       *gameplay.Engine
	now     time.Time
	dir     string
	ctx     *message.Context
	session *message.Session
}

func newWonderFixture(t *testing.T) *wonderFixture {
	t.Helper()
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	f := &wonderFixture{t: t, now: time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC), dir: t.TempDir()}
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.store.Close() })
	init := func(a string) *storage.Role {
		r := user.Initial(a)
		r.Set(5001, 14)
		r.Set(gameplay.Key(2004, 157), 1)
		r.Set(7095, 20)
		r.Set(gameplay.Key(13005, 101000), 5000)
		r.Set(gameplay.Key(13005, 110167), 1000000)
		r.Set(gameplay.Key(2004, 8001), 1)
		r.Set(1025, f.now.Unix()+86400)
		return r
	}
	r, err := f.store.LoadOrCreate("wonder-v270-test", func() *storage.Role { return init("wonder-v270-test") })
	if err != nil {
		t.Fatal(err)
	}
	f.e = &gameplay.Engine{Config: cfg, Now: func() time.Time { return f.now }}
	f.ctx = &message.Context{Store: f.store, Engine: f.e, Initialize: init}
	f.reg = message.NewRegistry()
	(&Module{Context: f.ctx}).registerWonderAppearance(f.reg)
	f.session = &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	return f
}
func (f *wonderFixture) call(op string, data any) message.Result {
	f.t.Helper()
	out, err := f.reg.Dispatch(f.session, proto.Request{Sequence: 17, Module: "wonder", Operation: op, Data: data})
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}
func (f *wonderFixture) mutate(fn func(*storage.Role) error) {
	f.t.Helper()
	if _, err := f.store.Transaction(f.session.Account, nil, fn); err != nil {
		f.t.Fatal(err)
	}
}
func (f *wonderFixture) load() *storage.Role {
	f.t.Helper()
	r, err := f.store.LoadOrCreate(f.session.Account, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func (f *wonderFixture) good(op string, data any) message.Result {
	f.t.Helper()
	o := f.call(op, data)
	if o.Response.Code != nil {
		f.t.Fatalf("%s: %+v", op, o.Response)
	}
	return o
}
func (f *wonderFixture) unchanged(op string, data any) {
	f.t.Helper()
	before, _ := json.Marshal(f.load())
	o := f.call(op, data)
	if o.Response.Code == nil {
		f.t.Fatalf("accepted %s", op)
	}
	after, _ := json.Marshal(f.load())
	if string(before) != string(after) {
		f.t.Fatalf("refusal changed persisted state: %s", op)
	}
}

func TestWonderVisitAtomicConcurrentAndReload(t *testing.T) {
	f := newWonderFixture(t)
	for _, arg := range []any{nil, 0, -1, 6, 1.5, map[string]any{"count": 1}} {
		f.unchanged("startBatchVisit", arg)
	}
	f.unchanged("startVisit", map[string]any{})
	f.unchanged("finishVisit", nil)
	f.good("startVisit", nil)
	f.unchanged("startVisit", nil)
	f.unchanged("finishVisit", nil)
	before := f.load()
	f.now = f.now.Add(31 * time.Second)
	var wg sync.WaitGroup
	results := make(chan message.Result, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := f.reg.Dispatch(f.session, proto.Request{Sequence: 20, Module: "wonder", Operation: "finishVisit"})
			if err != nil {
				t.Error(err)
			}
			results <- out
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for out := range results {
		if out.Response.Code == nil {
			wins++
			if out.Response.Data.(map[string]any)["awardData"] == nil {
				t.Fatal("award missing")
			}
		}
	}
	if wins != 1 {
		t.Fatal("claim successes", wins)
	}
	after := f.load()
	if gameplay.Get(after, 13095) != 1 || gameplay.Get(after, 6095)-gameplay.Get(before, 6095) != 100 || gameplay.Get(after, gameplay.Key(13005, 110167))-gameplay.Get(before, gameplay.Key(13005, 110167)) != 10 {
		t.Fatal("duplicate reward")
	}
	f.store.Close()
	var err error
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.ctx.Store = f.store
	f.unchanged("finishVisit", nil)
	if gameplay.Get(f.load(), 13095) != 1 {
		t.Fatal("restart lost receipt")
	}
	// Competing finish/batch calls may legitimately create more scenes, but
	// cannot exceed the daily five or claim an earlier receipt a second time.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			op := "startBatchVisit"
			var data any = int64(1)
			if i%2 == 0 {
				op = "finishVisit"
				data = nil
			}
			_, err := f.reg.Dispatch(f.session, proto.Request{Sequence: 30, Module: "wonder", Operation: op, Data: data})
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	r := f.load()
	if gameplay.Get(r, 10095) != 5 || gameplay.Get(r, 13095) != 5 || gameplay.Get(r, gameplay.Key(13005, 101000)) != 3900 {
		t.Fatal("mixed concurrent batch conservation")
	}
}

func TestWonderVisitRollbackAndPartialBatch(t *testing.T) {
	f := newWonderFixture(t)
	f.mutate(func(r *storage.Role) error { r.Set(1025, f.now.Unix()-1); return nil })
	f.unchanged("startBatchVisit", int64(1))
	f.mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(6161, f.e.Config.Constants.N("ASSISTANT_VERSION")), f.now.Unix())
		return nil
	})
	f.good("startVisit", nil)
	f.now = f.now.Add(31 * time.Second)
	// The final material grant refuses after earlier copper/population grants.
	f.mutate(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110167), int64(9007199254740991)); return nil })
	f.unchanged("finishVisit", nil)
	f.mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 110167), 0)
		r.Set(gameplay.Key(13005, 101000), 0)
		return nil
	})
	f.good("startBatchVisit", int64(5))
	if gameplay.Get(f.load(), 13095) != 1 || gameplay.Get(f.load(), 10095) != 1 {
		t.Fatal("partial batch lost existing receipt")
	}
	f.unchanged("startBatchVisit", int64(1))
	// Cross-day old receipt is claimable; a new-day free scene is charged once.
	f.now = f.now.Add(24 * time.Hour)
	f.mutate(func(r *storage.Role) error { r.Set(1025, f.now.Unix()+86400); return nil })
	f.good("startVisit", nil)
	f.now = f.now.Add(24 * time.Hour)
	f.mutate(func(r *storage.Role) error { r.Set(1025, f.now.Unix()+86400); return nil })
	f.good("startBatchVisit", int64(2))
	if gameplay.Get(f.load(), 10095) != 1 || gameplay.Get(f.load(), 13095) != 3 {
		t.Fatal("crossday batch counts")
	}
	// Malformed subsequent configuration rolls back the old receipt claim too.
	f.now = f.now.Add(24 * time.Hour)
	f.mutate(func(r *storage.Role) error { r.Set(1025, f.now.Unix()+86400); return nil })
	f.good("startVisit", nil)
	row := f.e.Config.Get("WonderPopularityLv", 20)
	f.mutate(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 101000), 10000); return nil })
	old := row["foreigner_trans"]
	row["foreigner_trans"] = 2
	f.unchanged("startBatchVisit", int64(2))
	row["foreigner_trans"] = old
	f.good("startBatchVisit", int64(1))
}

func TestWonderBuildAtomicRollback(t *testing.T) {
	f := newWonderFixture(t)
	f.mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 998), 1)
		r.Set(gameplay.Key(1126, 1), 1)
		r.Set(gameplay.Key(3126, 1), 10000)
		_, err := f.e.Trade(r, "trade", nil)
		return err
	})
	f.now = f.now.Add(1200 * time.Second)
	f.mutate(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110167), 0); return nil })
	f.unchanged("buildWonder", map[string]any{"tid": int64(1)})
	f.mutate(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110167), 1000000); return nil })
	f.good("buildWonder", map[string]any{"tid": int64(1)})
	if gameplay.Get(f.load(), gameplay.Key(16095, 1)) != 1 || gameplay.Get(f.load(), 10126) != 1 {
		t.Fatal("atomic build/settle")
	}
	f.unchanged("buildWonder", map[string]any{"tid": int64(1)})
}

func TestWonderWebSocketFrames(t *testing.T) {
	f := newWonderFixture(t)
	f.reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Account = f.session.Account
		s.RoleID = f.session.RoleID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"roleId": s.RoleID}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: f.reg})
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	frames := []string{}
	call := func(n int64, mod, op string, data any, want bool) {
		buf, _ := msgpack.Marshal(map[string]any{"": n, "mod": mod, "op": op, "data": data})
		if err := ws.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			t.Fatal(err)
		}
		for {
			ws.SetReadDeadline(time.Now().Add(20 * time.Second))
			_, buf, err := ws.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, base64.StdEncoding.EncodeToString(buf))
			var v map[string]msgpack.RawMessage
			if err = msgpack.Unmarshal(buf, &v); err != nil {
				t.Fatal(err)
			}
			var seq int64
			if err = msgpack.Unmarshal(v[""], &seq); err != nil {
				t.Fatal(err)
			}
			if seq == n {
				if (len(v["code"]) == 0 || string(v["code"]) == "\xc0") != want {
					t.Fatal(op, v)
				}
				break
			}
		}
	}
	call(101, "user", "login", nil, true)
	call(102, "wonder", "buildWonder", map[string]any{"tid": int64(1)}, true)
	call(103, "wonder", "startVisit", nil, true)
	call(104, "wonder", "finishVisit", nil, false)
	f.now = f.now.Add(31 * time.Second)
	call(105, "wonder", "finishVisit", nil, true)
	call(106, "wonder", "finishVisit", nil, false)
	call(107, "wonder", "startBatchVisit", int64(2), true)
	call(108, "wonder", "getAchievementReward", map[string]any{"tid": int64(1)}, true)
	call(109, "wonder", "getAchievementReward", map[string]any{"tid": int64(1)}, false)
	f.mutate(func(r *storage.Role) error { r.Set(7095, 1); return nil })
	call(110, "wonder", "popularityLvUp", nil, true)
	if p := os.Getenv("WONDER_BINARY_OUT"); p != "" {
		b, _ := json.Marshal(frames)
		if err = os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	fmt.Println("real gateway WS frames captured; isolated temp Store; not native UI")
}
