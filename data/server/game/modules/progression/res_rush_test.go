package progression

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

type rushFixture struct {
	t          *testing.T
	store      *storage.Store
	reg        *message.Registry
	e          *gameplay.Engine
	m          *Module
	actors     []*storage.Role
	now        time.Time
	dir, world string
}

func newRush(t *testing.T, workers int64) *rushFixture {
	t.Helper()
	f := &rushFixture{t: t, dir: t.TempDir(), world: "\x00test/resrush/" + t.Name(), now: time.Unix(1793000000, 0)}
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	f.e = &gameplay.Engine{Config: cfg, Now: func() time.Time { return f.now }}
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		a := fmt.Sprintf("resrush-%s-%d", t.Name(), i)
		r, er := f.store.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error {
			r.ID = 10000000001 + int64(i)
			r.Set(1001, r.ID)
			r.Set(1061, 887269)
			r.Set(gameplay.Key(2004, 5007), true)
			r.Set(gameplay.Key(3020, 402), 1)
			r.Set(gameplay.Key(2020, 402), 1)
			r.Set(gameplay.Key(4020, 402), workers)
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		f.actors = append(f.actors, r)
	}
	f.bind()
	return f
}
func (f *rushFixture) bind() {
	f.reg = message.NewRegistry()
	f.m = &Module{Context: &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}}
	f.m.registerResRush(f.reg, f.world)
}
func (f *rushFixture) session(i int) *message.Session {
	return &message.Session{Account: f.actors[i].Account, RoleID: f.actors[i].ID, Authenticated: true}
}
func (f *rushFixture) call(i int, op string, arg any) message.Result {
	f.t.Helper()
	r, err := f.reg.Dispatch(f.session(i), proto.Request{Sequence: 1, Module: "resRush", Operation: op, Data: arg})
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func rushOK(t *testing.T, r message.Result) any {
	t.Helper()
	if r.Response.Code != nil {
		t.Fatal(r.Response.Code)
	}
	return r.Response.Data
}
func (f *rushFixture) load(i int) *storage.Role {
	r, e := f.store.LoadOrCreate(f.actors[i].Account, func() *storage.Role { return user.Initial(f.actors[i].Account) })
	if e != nil {
		f.t.Fatal(e)
	}
	return r
}
func (f *rushFixture) worldRole() *storage.Role {
	r, e := f.store.LoadOrCreate(f.world, func() *storage.Role { return &storage.Role{Account: f.world, Attributes: map[string]any{}} })
	if e != nil {
		f.t.Fatal(e)
	}
	return r
}
func (f *rushFixture) edit(i int, fn func(*storage.Role)) {
	_, e := f.store.Transaction(f.actors[i].Account, func() *storage.Role { return user.Initial(f.actors[i].Account) }, func(r *storage.Role) error { fn(r); return nil })
	if e != nil {
		f.t.Fatal(e)
	}
}
func TestResRushConcurrentThrottleAndMissingActorReadOnly(t *testing.T) {
	f := newRush(t, 10)
	if _, err := f.m.resRushSample(f.session(0), f.world, false); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(f.dir, "*.json"))
	mtimes := map[string]time.Time{}
	for _, p := range files {
		info, _ := os.Stat(p)
		mtimes[p] = info.ModTime()
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := f.m.resRushSample(f.session(i%3), f.world, false); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	for p, at := range mtimes {
		info, _ := os.Stat(p)
		if !info.ModTime().Equal(at) {
			t.Fatal("throttle wrote world/player", filepath.Base(p))
		}
	}
	ghost := &message.Session{Account: "missing-actor", RoleID: 123456, Authenticated: true}
	if _, err := f.m.resRushSample(ghost, f.world, false); !gameplay.IsRefusal(err) {
		t.Fatal("missing actor", err)
	}
	after, _ := filepath.Glob(filepath.Join(f.dir, "*.json"))
	if len(after) != len(files) {
		t.Fatal("read created actor")
	}
	f.edit(0, func(r *storage.Role) { r.ID++ })
	if _, err := f.m.resRushSample(f.session(0), f.world, false); !gameplay.IsRefusal(err) {
		t.Fatal("throttle hid identity change", err)
	}
}

func TestResRushWebSocketOriginalConsumerFrames(t *testing.T) {
	f := newRush(t, 1000000)
	f.reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		i, ok := message.Integer(q.Data)
		if !ok || i < 0 || i > 2 {
			return message.Result{}, fmt.Errorf("invalid fixture actor")
		}
		s.Account, s.RoleID, s.Authenticated = f.actors[i].Account, f.actors[i].ID, true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"roleId": s.RoleID}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: f.reg})
	defer srv.Close()
	frames := []string{}
	connect := func() *websocket.Conn {
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	call := func(ws *websocket.Conn, seq int64, mod, op string, data any, success bool) {
		buf, _ := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if err := ws.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			t.Fatal(err)
		}
		for {
			ws.SetReadDeadline(time.Now().Add(10 * time.Second))
			_, buf, err := ws.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, base64.StdEncoding.EncodeToString(buf))
			var frame map[string]any
			if err = msgpack.Unmarshal(buf, &frame); err != nil {
				t.Fatal(err)
			}
			if n, ok := message.Integer(frame[""]); ok && n == seq {
				if (frame["code"] == nil) != success {
					t.Fatal(seq, frame)
				}
				return
			}
		}
	}
	ws := connect()
	call(ws, 101, "user", "login", int64(0), true)
	call(ws, 102, "resRush", "getRank", map[string]any{"tid": int64(100001)}, true)
	call(ws, 103, "resRush", "getTaskAward", map[string]any{"tid": int64(1)}, true)
	call(ws, 104, "resRush", "getTaskAward", map[string]any{"tid": int64(1)}, false)
	call(ws, 105, "resRush", "getAchieveAward", nil, true)
	call(ws, 106, "resRush", "getServerAward", map[string]any{"tid": int64(100001)}, true)
	call(ws, 107, "resRush", "thumbsUp", map[string]any{"tid": int64(100001)}, true)
	call(ws, 108, "resRush", "thumbsUp", map[string]any{"tid": int64(100001)}, false)
	call(ws, 109, "resRush", "tryCompensateTaskAward", nil, true)
	call(ws, 110, "resRush", "getRank", map[string]any{"tid": int64(100001)}, true)
	ws.Close()
	f.store.Close()
	var err error
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.m.Context.Store = f.store
	ws = connect()
	call(ws, 201, "user", "login", int64(0), true)
	call(ws, 202, "resRush", "getTaskAward", map[string]any{"tid": int64(1)}, false)
	call(ws, 203, "resRush", "getRank", map[string]any{"tid": int64(100001)}, true)
	ws2 := connect()
	call(ws2, 301, "user", "login", int64(1), true)
	call(ws2, 302, "resRush", "getRank", map[string]any{"tid": int64(100001)}, true)
	call(ws2, 303, "resRush", "getTaskAward", map[string]any{"tid": int64(2)}, true)
	f.now = f.now.Add(10800 * time.Second)
	call(ws, 304, "resRush", "getRank", map[string]any{"tid": int64(100002)}, true)
	call(ws, 305, "resRush", "tryCompensateTaskAward", nil, true)
	call(ws, 306, "resRush", "tryCompensateTaskAward", nil, true)
	if out := os.Getenv("RESRUSH_BINARY_OUT"); out != "" {
		b, _ := json.Marshal(frames)
		if err = os.WriteFile(out, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResRushSixRoutesAndOriginalFrames(t *testing.T) {
	f := newRush(t, 1000000)
	frames := []string{}
	call := func(i int, op string, arg any) message.Result {
		r := f.call(i, op, arg)
		r.Response.Sequence = int64(len(frames) + 1)
		b, err := msgpack.Marshal(r.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, base64.StdEncoding.EncodeToString(b))
		return r
	}
	rank := rushOK(t, call(0, "getRank", map[string]any{"tid": int64(100001)})).(map[string]any)["rankList"].([]any)
	if len(rank) != 3 || gameconfig.Number(rank[0].(map[string]any)["roleId"]) != f.actors[0].ID {
		t.Fatal("real tie rank", rank)
	}
	if gameplay.Get(f.load(0), gameplay.Key(10129, 100001)) != f.actors[0].ID {
		t.Fatal("target not reached", rank)
	}
	award := rushOK(t, call(0, "getTaskAward", map[string]any{"tid": int64(1)})).(*gameplay.Award)
	if len(award.IDs) != 2 {
		t.Fatal(award)
	}
	_, err := f.store.Transaction(f.actors[0].Account, func() *storage.Role { return user.Initial(f.actors[0].Account) }, func(r *storage.Role) error {
		if er := f.e.UnlockDecoration(r, "unlockBubble", 3); er != nil {
			return er
		}
		return f.e.UseDecoration(r, "useBubble", 3)
	})
	if err != nil {
		t.Fatal("real token chain", err)
	}
	if gameplay.Get(f.load(0), 8003) != 3 || gameplay.Get(f.load(0), gameplay.Key(13005, 119802)) != 0 {
		t.Fatal("bubble inventory/equip")
	}
	rushOK(t, call(0, "getAchieveAward", nil))
	rushOK(t, call(0, "getServerAward", map[string]any{"tid": int64(100001)}))
	rushOK(t, call(0, "thumbsUp", map[string]any{"tid": int64(100001)}))
	if call(0, "thumbsUp", map[string]any{"tid": int64(100001)}).Response.Code == nil {
		t.Fatal("duplicate cheer")
	}
	f.now = f.now.Add(10800 * time.Second)
	rushOK(t, call(0, "tryCompensateTaskAward", nil))
	if gameplay.Get(f.load(0), 8129) != 100002 || gameplay.Get(f.load(0), gameplay.Key(1129, 4)) != 1 {
		t.Fatal("next stage/compensation")
	}
	rushOK(t, call(0, "getRank", map[string]any{"tid": int64(100001)}))
	if p := os.Getenv("RESRUSH_WIRE_OUT"); p != "" {
		b, _ := json.MarshalIndent(frames, "", "  ")
		if err = os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func TestResRushConcurrentRollbackOverflowAndReopen(t *testing.T) {
	f := newRush(t, 1000000)
	rushOK(t, f.call(0, "getRank", map[string]any{"tid": int64(100001)}))
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := f.reg.Dispatch(f.session(1), proto.Request{Sequence: 1, Module: "resRush", Operation: "thumbsUp", Data: map[string]any{"tid": int64(100001)}})
			mu.Lock()
			defer mu.Unlock()
			if e != nil {
				t.Error(e)
			}
			if r.Response.Code == nil {
				success++
			}
		}()
	}
	wg.Wait()
	if success != 1 {
		t.Fatal(success)
	}
	f.edit(2, func(r *storage.Role) { r.Set(gameplay.Key(13005, 101000), int64(9007199254740991)) })
	if f.call(2, "thumbsUp", map[string]any{"tid": int64(100001)}).Response.Code == nil {
		t.Fatal("overflow accepted")
	}
	if gameplay.Get(f.load(2), gameplay.Key(4129, 100001)) != 0 {
		t.Fatal("overflow consumed receipt")
	}
	f.edit(2, func(r *storage.Role) { r.Set(gameplay.Key(13005, 101000), 0) })
	before, _ := json.Marshal(f.load(2))
	a := f.actors[2].Account
	_, err := f.store.TransactionMany(map[string]func() *storage.Role{a: func() *storage.Role { return user.Initial(a) }, f.world: func() *storage.Role { return f.worldRole() }}, func(rs map[string]*storage.Role) error {
		_, er := f.e.ResRushAction(rs[f.world], rs[a], "thumbsUp", 100001)
		if er != nil {
			return er
		}
		return errors.New("injected after grant")
	})
	if err == nil {
		t.Fatal("rollback injection")
	}
	after, _ := json.Marshal(f.load(2))
	if string(before) != string(after) {
		t.Fatal("partial grant escaped")
	}
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.bind()
	rushOK(t, f.call(2, "thumbsUp", map[string]any{"tid": int64(100001)}))
	if gameplay.Get(f.load(2), gameplay.Key(13005, 101000)) != 10 {
		t.Fatal("reopen award")
	}
}
func TestResRushMigrationIdentityAndArguments(t *testing.T) {
	f := newRush(t, 1000000)
	f.edit(0, func(r *storage.Role) {
		r.Set(8129, 100037)
		r.Set(gameplay.Key(10129, 100001), 999)
		r.Set(gameplay.Key(12129, 100001), 1)
		r.Set(gameplay.Key(4129, 100001), true)
		r.Set(gameplay.Key(13005, 101000), 77)
	})
	rushOK(t, f.call(0, "getRank", map[string]any{"tid": int64(100001)}))
	if gameplay.Get(f.load(0), 8129) != 100001 || gameplay.Get(f.load(0), gameplay.Key(13005, 101000)) != 77 {
		t.Fatal("migration changed assets")
	}
	if f.call(0, "thumbsUp", map[string]any{"tid": int64(100001)}).Response.Code == nil {
		t.Fatal("migrated receipt repaid")
	}
	before, _ := json.Marshal(f.worldRole())
	for _, arg := range []any{nil, map[string]any{"tid": 1.5}, map[string]any{"tid": int64(100001), "extra": 1}, map[string]any{"tid": int64(-1)}} {
		if f.call(0, "thumbsUp", arg).Response.Code == nil {
			t.Fatal("invalid argument", arg)
		}
	}
	after, _ := json.Marshal(f.worldRole())
	if string(before) != string(after) {
		t.Fatal("malformed request mutated producer")
	}
	f.edit(1, func(r *storage.Role) { r.ID++ })
	if f.call(0, "getRank", map[string]any{"tid": int64(100001)}).Response.Code == nil {
		t.Fatal("duplicate role identity accepted")
	}
	f.edit(1, func(r *storage.Role) { r.ID = f.actors[1].ID; r.Set(1061, 887270) })
	if f.call(1, "thumbsUp", map[string]any{"tid": int64(100001)}).Response.Code == nil {
		t.Fatal("cross server migration paid")
	}
}
func TestResRushProducerHeartbeatAndDiscountExpiry(t *testing.T) {
	f := newRush(t, 10)
	changed, err := f.reg.PollChanges(f.session(0))
	if err != nil || len(changed) == 0 {
		t.Fatal("heartbeat bootstrap", err)
	}
	r := f.load(0)
	if !f.e.ResRushDiscount(r, 402) || gameplay.Get(r, 13129) != 1 {
		t.Fatal("no real current-stage discount")
	}
	if f.e.ResRushDiscount(r, 401) {
		t.Fatal("discount leaked")
	}
	cut, err := f.e.ResRushUpgradeCost(r, 402, 100001, 1000)
	if err != nil || cut != 900 {
		t.Fatal("cost", cut, err)
	}
	land, err := f.e.ResRushUpgradeCost(r, 402, 110005, 1000)
	if err != nil || land != 1000 {
		t.Fatal("land", land, err)
	}
	// Actual production input change, never writing a score or winner.
	f.edit(0, func(r *storage.Role) { r.Set(gameplay.Key(4020, 402), 1000000) })
	f.now = f.now.Add(6 * time.Second)
	if _, err = f.reg.PollChanges(f.session(0)); err != nil {
		t.Fatal(err)
	}
	r = f.load(0)
	if f.e.ResRushDiscount(r, 402) || gameplay.Get(r, 9129) == 0 {
		t.Fatal("closing did not revoke discount")
	}
	frozen := gameplay.Get(r, gameplay.Key(12129, 100001))
	f.edit(1, func(r *storage.Role) { r.Set(gameplay.Key(4020, 402), 2000000) })
	rushOK(t, f.call(1, "getRank", map[string]any{"tid": int64(100001)}))
	if gameplay.Get(f.load(0), gameplay.Key(12129, 100001)) != frozen {
		t.Fatal("frozen ranking changed")
	}
	f.now = f.now.Add(10800 * time.Second)
	rushOK(t, f.call(0, "getRank", map[string]any{"tid": int64(100002)}))
	if f.e.ResRushDiscount(f.load(0), 402) {
		t.Fatal("old stage discount survived")
	}
}

func TestResRushLocalCapacityRefusalNoTruncation(t *testing.T) {
	f := newRush(t, 0)
	for i := 0; i < 125; i++ {
		a := fmt.Sprintf("cap-%d", i)
		_, err := f.store.Transaction(a, func() *storage.Role { return &storage.Role{ID: int64(i + 1), Account: a, Attributes: map[string]any{}} }, func(r *storage.Role) error { r.Set(1061, 887269); r.Set(gameplay.Key(2004, 5007), true); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	if f.call(0, "getRank", map[string]any{"tid": int64(100001)}).Response.Code == nil {
		t.Fatal("truncated world accepted")
	}
	w, err := gameplay.ReadResRush(f.worldRole())
	if err != nil || w != nil {
		t.Fatal("capacity failure partially opened world", err)
	}
	_ = filepath.Base(f.dir)
}

func TestResRushSamplingCostAndNoChangeWrites(t *testing.T) {
	for _, size := range []int{50, 127} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			f := newRush(t, 10)
			for i := 3; i < size; i++ {
				a := fmt.Sprintf("load-%d", i)
				_, err := f.store.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error {
					r.ID = 10000000001 + int64(i)
					r.Set(1061, 887269)
					r.Set(gameplay.Key(2004, 5007), true)
					r.Set(gameplay.Key(3020, 402), 1)
					r.Set(gameplay.Key(2020, 402), 1)
					r.Set(gameplay.Key(4020, 402), 10)
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			start := time.Now()
			if _, err := f.m.resRushSample(f.session(0), f.world, false); err != nil {
				t.Fatal(err)
			}
			initial := time.Since(start)
			files, err := filepath.Glob(filepath.Join(f.dir, "*.json"))
			if err != nil {
				t.Fatal(err)
			}
			mtimes := map[string]time.Time{}
			for _, p := range files {
				b, _ := os.ReadFile(p)
				var r storage.Role
				if json.Unmarshal(b, &r) == nil && r.Account != f.world {
					info, _ := os.Stat(p)
					mtimes[p] = info.ModTime()
				}
			}
			f.now = f.now.Add(6 * time.Second)
			start = time.Now()
			if _, err = f.m.resRushSample(f.session(0), f.world, false); err != nil {
				t.Fatal(err)
			}
			unchanged := time.Since(start)
			t.Logf("roles=%d initial=%s unchanged=%s", size, initial, unchanged)
			for p, at := range mtimes {
				info, _ := os.Stat(p)
				if !info.ModTime().Equal(at) {
					t.Fatal("unchanged role rewritten", filepath.Base(p))
				}
			}
			start = time.Now()
			for i := 0; i < 10; i++ {
				if _, err = f.m.resRushSample(f.session(i%3), f.world, false); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("roles=%d initial=%s unchanged=%s ten-throttled=%s; unchanged player files rewritten=0", size, initial, unchanged, time.Since(start))
			for p, at := range mtimes {
				info, _ := os.Stat(p)
				if !info.ModTime().Equal(at) {
					t.Fatal("throttled role rewritten", filepath.Base(p))
				}
			}
		})
	}
}

func TestResRushSingleAndOneKeyCostsAgree(t *testing.T) {
	f := newRush(t, 10)
	rushOK(t, f.call(0, "getRank", map[string]any{"tid": int64(100001)}))
	r := f.load(0)
	r.Set(5001, 10)
	r.Set(gameplay.Key(27020, f.e.Factory(402).N("tid")), 100)
	for _, item := range f.e.Config.Get("Build", 402).A("lv_cost") {
		r.Set(gameplay.Key(13005, gameconfig.Number(item)), 1000000000)
	}
	b, _ := json.Marshal(r)
	one := new(storage.Role)
	batch := new(storage.Role)
	_ = json.Unmarshal(b, one)
	_ = json.Unmarshal(b, batch)
	if err := f.e.LevelBuild(one, 402); err != nil {
		t.Fatal("single", err)
	}
	if _, err := f.e.BuildOneKey(batch, 402, 1, 0, false); err != nil {
		t.Fatal("one key", err)
	}
	for _, item := range f.e.Config.Get("Build", 402).A("lv_cost") {
		id := gameconfig.Number(item)
		if gameplay.Get(one, gameplay.Key(13005, id)) != gameplay.Get(batch, gameplay.Key(13005, id)) {
			t.Fatal("cost mismatch", id)
		}
	}
}

func TestResRushAllStagesFinishWithoutInventingPastWinners(t *testing.T) {
	f := newRush(t, 0)
	f.edit(0, func(r *storage.Role) {
		for _, b := range f.e.Config.Tables["Build"] {
			if b.N("type") == 2 {
				r.Set(gameplay.Key(3020, b.N("tid")), 1)
				r.Set(gameplay.Key(2020, b.N("tid")), 1)
				r.Set(gameplay.Key(4020, b.N("tid")), 1000000000)
			}
		}
	})
	// Later stages require 5 actual unlocked factories. Supply real fixture roles,
	// never stage/winner records. This remains local synthetic test data.
	for i := 0; i < 3; i++ {
		a := fmt.Sprintf("final-extra-%d", i)
		_, err := f.store.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error {
			r.ID = 20000000000 + int64(i)
			r.Set(1061, 887269)
			r.Set(gameplay.Key(2004, 5007), true)
			for _, b := range f.e.Config.Tables["Build"] {
				if b.N("type") == 2 {
					r.Set(gameplay.Key(3020, b.N("tid")), 1)
					r.Set(gameplay.Key(2020, b.N("tid")), 1)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	f.edit(1, func(r *storage.Role) {
		for _, b := range f.e.Config.Tables["Build"] {
			if b.N("type") == 2 {
				r.Set(gameplay.Key(3020, b.N("tid")), 1)
				r.Set(gameplay.Key(2020, b.N("tid")), 1)
			}
		}
	})
	for i, typ := range f.e.Config.Tables["ResRushType"] {
		rushOK(t, f.call(0, "getRank", map[string]any{"tid": typ.N("tid")}))
		w, err := gameplay.ReadResRush(f.worldRole())
		if err != nil {
			t.Fatal(err)
		}
		s := w.Stages[typ.N("tid")]
		if s == nil || s.Closed == 0 || len(w.Stages) != i+1 {
			t.Fatal("unclosed or invented future stage", i, s)
		}
		f.now = f.now.Add(time.Duration(typ.N("show_time")) * time.Second)
	}
	rushOK(t, f.call(0, "tryCompensateTaskAward", nil))
	if gameplay.Get(f.load(0), 13129) != 0 {
		t.Fatal("final activity still open")
	}
	if f.e.ResRushDiscount(f.load(0), 402) {
		t.Fatal("closed activity has discount")
	}
}
