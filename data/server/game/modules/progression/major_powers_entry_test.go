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

type majorFixture struct {
	t      *testing.T
	a, b   *storage.Store
	ra, rb *message.Registry
	actors []*storage.Role
	world  string
	now    time.Time
	e      *gameplay.Engine
	reopen func() *message.Registry
}

func newMajorFixture(t *testing.T) *majorFixture {
	t.Helper()
	f := &majorFixture{t: t, now: time.Date(2026, 10, 24, 11, 0, 0, 0, time.FixedZone("server", 28800))}
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	f.e = &gameplay.Engine{Config: cfg, Now: func() time.Time { return f.now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	f.a = open()
	f.b = f.a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		f.b = open()
	}
	prefix := fmt.Sprintf("major-entry-test-%d", time.Now().UnixNano())
	f.world = "\x00test/" + prefix
	for i := 0; i < 4; i++ {
		a := fmt.Sprintf("%s-%d", prefix, i)
		r, err := f.a.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error {
			r.Set(1061, 1)
			if i == 3 {
				r.Set(1061, 2)
			}
			r.Set(24001, int64(100+i*100))
			r.Set(gameplay.Key(2004, 5888), true)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		f.actors = append(f.actors, r)
	}
	build := func(store *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: store, Engine: f.e, Initialize: user.Initial}}
		m.registerMajorPowersEntryWorld(reg, f.world)
		return reg
	}
	f.ra = build(f.a)
	f.rb = build(f.b)
	f.reopen = func() *message.Registry { return build(open()) }
	return f
}
func (f *majorFixture) call(reg *message.Registry, i int, op string, data any) message.Result {
	f.t.Helper()
	r, err := reg.Dispatch(&message.Session{Account: f.actors[i].Account, RoleID: f.actors[i].ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "majorPowers", Operation: op, Data: data})
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func majorLoad(visit any) map[string]any {
	return map[string]any{"seat": true, "data": true, "servers": true, "decrees": true, "visitId": visit}
}
func majorBattle(index, target int64) map[string]any {
	return map[string]any{"index": index, "target": target}
}
func majorOK(t *testing.T, r message.Result) map[string]any {
	t.Helper()
	if r.Response.Code != nil {
		t.Fatal(r.Response.Code)
	}
	return r.Response.Data.(map[string]any)
}
func TestMajorEntryPersistenceAndExactTargets(t *testing.T) {
	f := newMajorFixture(t)
	d := majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	seats := d["seats"].([]gameplay.MajorSeat)
	if len(seats) != 10 || seats[0].Tid != 2 || seats[9].Tid != 11 {
		t.Fatal(seats)
	}
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(1, 0)))
	if f.call(f.rb, 1, "battle", majorBattle(1, 0)).Response.Code == nil {
		t.Fatal("stale target accepted")
	}
	d = majorOK(t, f.call(f.rb, 1, "battle", majorBattle(1, f.actors[0].ID)))
	if d["win"] != true {
		t.Fatal(d)
	}
	if f.call(f.rb, 1, "battle", majorBattle(1, f.actors[0].ID)).Response.Code == nil {
		t.Fatal("repeated old target accepted")
	}
	old, err := f.a.LoadOrCreate(f.actors[0].Account, func() *storage.Role { return nil })
	if err != nil || gameplay.Get(old, 4158) != 0 {
		t.Fatal("loser still seated", err)
	}
	d = majorOK(t, f.call(f.reopen(), 1, "load", majorLoad(nil)))
	if d["seats"].([]gameplay.MajorSeat)[0].Occupier != f.actors[1].ID {
		t.Fatal("reopen lost board")
	}
	p := d["data"].(map[string]any)
	if gameconfig.Number(p["decree"]) != 5000 {
		t.Fatal(p)
	}
	majorOK(t, f.call(f.rb, 1, "battle", majorBattle(2, 0)))
	d = majorOK(t, f.call(f.ra, 1, "load", majorLoad(nil)))
	seats = d["seats"].([]gameplay.MajorSeat)
	if seats[0].Occupier != 0 || seats[1].Occupier != f.actors[1].ID {
		t.Fatal("duplicate seat")
	}
	if gameconfig.Number(d["data"].(map[string]any)["decree"]) != 5000 {
		t.Fatal("duplicate first reward")
	}
	for _, v := range []any{int64(-1), "1", float64(1.5), f.actors[3].ID, int64(999999999)} {
		if f.call(f.ra, 0, "load", majorLoad(v)).Response.Code == nil {
			t.Fatal("bad visit", v)
		}
	}
	if f.call(f.ra, 0, "load", map[string]any{}).Response.Code == nil {
		t.Fatal("missing fields")
	}
	invalid := majorLoad(nil)
	delete(invalid, "visitId")
	invalid["unexpected"] = nil
	if f.call(f.ra, 0, "load", invalid).Response.Code == nil {
		t.Fatal("unknown selection accepted")
	}
	f.now = f.now.Add(13 * time.Hour)
	if f.call(f.ra, 2, "battle", majorBattle(3, 0)).Response.Code == nil {
		t.Fatal("settlement lock")
	}
}
func TestMajorEntryConcurrentRollbackAndTitles(t *testing.T) {
	f := newMajorFixture(t)
	majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	var wg sync.WaitGroup
	out := make(chan message.Result, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := f.ra
			if i == 1 {
				reg = f.rb
			}
			out <- f.call(reg, i, "battle", majorBattle(1, 0))
		}(i)
	}
	wg.Wait()
	close(out)
	success := 0
	for r := range out {
		if r.Response.Code == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("%d winners", success)
	}
	// A real callback error after the engine writes must roll back board, player and first reward.
	w, err := f.a.LoadOrCreate(f.world, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	before := string(w.Data[gameplay.MajorPowersWorldKey])
	a := f.actors[2]
	inits := map[string]func() *storage.Role{f.world: func() *storage.Role { return w }, a.Account: func() *storage.Role { return a }}
	world, _ := gameplay.ReadMajorWorld(w)
	for _, s := range world.Servers[1].Seats {
		if s.Occupier > 0 {
			for _, r := range f.actors {
				if r.ID == s.Occupier {
					rr := r
					inits[r.Account] = func() *storage.Role { return rr }
				}
			}
		}
	}
	_, err = f.a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		roles := map[int64]*storage.Role{}
		for account, r := range rs {
			if account != f.world {
				roles[r.ID] = r
			}
		}
		if _, e := f.e.MajorPowersEntry(rs[f.world], rs[a.Account], roles, "battle", 2, 0); e != nil {
			return e
		}
		return fmt.Errorf("forced major rollback")
	})
	if err == nil {
		t.Fatal("rollback accepted")
	}
	w, _ = f.a.LoadOrCreate(f.world, func() *storage.Role { return nil })
	if string(w.Data[gameplay.MajorPowersWorldKey]) != before {
		t.Fatal("partial board committed")
	}
	r, _ := f.a.LoadOrCreate(a.Account, func() *storage.Role { return nil })
	if len(r.Data[gameplay.MajorPowersPlayerKey]) != 0 || gameplay.Get(r, 4158) != 0 {
		t.Fatal("partial actor committed")
	}
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(3, 0)))
	_, err = f.a.Transaction(f.actors[1].Account, func() *storage.Role { return user.Initial(f.actors[1].Account) }, func(r *storage.Role) error { r.Set(24001, 100); return nil })
	if err != nil {
		t.Fatal(err)
	}
	d := majorOK(t, f.call(f.rb, 1, "battle", majorBattle(3, f.actors[0].ID)))
	if d["win"] != false {
		t.Fatal("tie did not defend")
	}
	title := f.e.Config.Tables["LeaderTitle"][0]
	_, err = f.a.Transaction(f.actors[1].Account, func() *storage.Role { return user.Initial(f.actors[1].Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(12003, title.N("tid")), f.now.Unix()); return nil })
	if err != nil {
		t.Fatal(err)
	}
	d = majorOK(t, f.call(f.rb, 1, "battle", majorBattle(3, f.actors[0].ID)))
	honors := d["myHonors"].([]int64)
	if len(honors) != 1 {
		t.Fatal("expiry boundary title missing", honors)
	}
	if d["win"] != true {
		t.Fatal("current title rate did not affect outcome")
	}
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(4, 0)))
	f.now = f.now.Add(time.Second)
	d = majorOK(t, f.call(f.rb, 1, "battle", majorBattle(4, f.actors[0].ID)))
	if d["win"] != false || len(d["myHonors"].([]int64)) != 0 {
		t.Fatal("expired title used", d)
	}
}

func TestMajorEntryWebSocketsAndWire(t *testing.T) {
	f := newMajorFixture(t)
	reg := f.ra
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		n, _ := message.Integer(q.Data)
		if n < 0 || n >= int64(len(f.actors)) {
			return message.Result{}, fmt.Errorf("bad test login")
		}
		s.Account = f.actors[n].Account
		s.RoleID = f.actors[n].ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	frames := []any{}
	binary := []string{}
	connect := func() *websocket.Conn {
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	a, b := connect(), connect()
	send := func(ws *websocket.Conn, n int64, module, op string, data any) {
		buf, err := msgpack.Marshal(map[string]any{"": n, "mod": module, "op": op, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		if err = ws.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			t.Fatal(err)
		}
	}
	read := func(ws *websocket.Conn) map[string]any {
		ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, buf, err := ws.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err = msgpack.Unmarshal(buf, &v); err != nil {
			t.Fatal(err)
		}
		frames = append(frames, v)
		binary = append(binary, base64.StdEncoding.EncodeToString(buf))
		return v
	}
	send(a, 1, "user", "login", int64(0))
	read(a)
	send(b, 2, "user", "login", int64(1))
	read(b)
	send(a, 3, "majorPowers", "load", majorLoad(nil))
	r := read(a)
	if r["code"] != nil {
		t.Fatal(r)
	}
	send(a, 4, "majorPowers", "battle", map[string]any{"index": 1, "target": nil})
	r = read(a)
	if r["code"] != nil {
		t.Fatal("empty target null refused", r)
	}
	send(b, 5, "majorPowers", "load", majorLoad(f.actors[0].ID))
	read(b)
	send(b, 6, "majorPowers", "battle", majorBattle(1, f.actors[0].ID))
	r = read(b)
	if gameplayNumber(r["opCode"]) != 588802003 {
		t.Fatal("log push not before response", r)
	}
	r = read(b)
	if gameplayNumber(r[""]) != 6 {
		t.Fatal(r)
	}
	if err := a.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
		t.Fatal(err)
	}
	read(a)
	r = read(a)
	if gameplayNumber(r["opCode"]) != 588802003 {
		t.Fatal("opponent heartbeat log missing", r)
	}
	send(a, 7, "majorPowers", "load", majorLoad(nil))
	r = read(a)
	if gameplayNumber(r[""]) != 7 {
		t.Fatal(r)
	}
	if err := a.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
		t.Fatal(err)
	}
	read(a)
	send(a, 8, "majorPowers", "battle", majorBattle(1, 0))
	r = read(a)
	if r["code"] == nil {
		t.Fatal("stale target accepted")
	}
	send(a, 9, "majorPowers", "load", majorLoad(nil))
	r = read(a)
	if gameplayNumber(r[""]) != 9 || r["code"] != nil {
		t.Fatal("connection did not survive", r)
	}
	// Successful login on the same socket must clear the previous log baseline.
	send(a, 10, "user", "login", int64(0))
	read(a)
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(2, 0)))
	majorOK(t, f.call(f.rb, 1, "battle", majorBattle(2, f.actors[0].ID)))
	if err := a.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
		t.Fatal(err)
	}
	read(a)
	send(a, 11, "majorPowers", "load", majorLoad(nil))
	r = read(a)
	if gameplayNumber(r[""]) != 11 {
		t.Fatal("same-socket relogin retained log baseline", r)
	}
	if p := os.Getenv("MAJOR_WIRE_OUT"); p != "" {
		buf, err := json.MarshalIndent(frames, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, buf, 0600); err != nil {
			t.Fatal(err)
		}
		buf, _ = json.Marshal(binary)
		if err = os.WriteFile(p+".binary.json", buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMajorEntrySafeIntegerBoundary(t *testing.T) {
	f := newMajorFixture(t)
	set := func(i int, n int64) {
		_, err := f.a.Transaction(f.actors[i].Account, func() *storage.Role { return user.Initial(f.actors[i].Account) }, func(r *storage.Role) error { r.Set(24001, n); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	set(0, 9007199254740990)
	set(1, 9007199254740991)
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(1, 0)))
	d := majorOK(t, f.call(f.rb, 1, "battle", majorBattle(1, f.actors[0].ID)))
	if d["win"] != true {
		t.Fatal("large safe integer difference lost", d)
	}
	set(2, 9007199254740993)
	if f.call(f.ra, 2, "battle", majorBattle(2, 0)).Response.Code == nil {
		t.Fatal("unsafe storage integer accepted")
	}
	r, err := f.a.LoadOrCreate(f.actors[2].Account, func() *storage.Role { return user.Initial(f.actors[2].Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 4158) != 0 || len(r.Data[gameplay.MajorPowersPlayerKey]) != 0 {
		t.Fatal("unsafe integer partially committed")
	}
}

func TestMajorEntryViewReloadAndCrossStore(t *testing.T) {
	f := newMajorFixture(t)
	s := &message.Session{Account: f.actors[0].Account, RoleID: f.actors[0].ID, Authenticated: true}
	call := func(op string, d any) message.Result {
		r, err := f.ra.Dispatch(s, proto.Request{Sequence: 1, Module: "majorPowers", Operation: op, Data: d})
		if err != nil {
			t.Fatal(err)
		}
		majorOK(t, r)
		return r
	}
	call("load", majorLoad(nil))
	call("battle", majorBattle(1, 0))
	majorOK(t, f.call(f.rb, 1, "battle", majorBattle(1, f.actors[0].ID)))
	pushes, err := f.ra.PollPushes(s)
	if err != nil || len(pushes) != 1 {
		t.Fatal("cross store committed log absent", pushes, err)
	}
	first := gameconfig.Number(pushes[0].Data.(map[string]any)["log"].(map[string]any)["eventId"])
	majorOK(t, f.call(f.rb, 0, "battle", majorBattle(1, f.actors[1].ID)))
	pushes, err = f.ra.PollPushes(s)
	if err != nil || len(pushes) != 1 || gameconfig.Number(pushes[0].Data.(map[string]any)["log"].(map[string]any)["eventId"]) <= first {
		t.Fatal("cross store log sequence did not advance", pushes, err)
	}
	pushes, err = f.ra.PollPushes(s)
	if err != nil || len(pushes) != 0 {
		t.Fatal("duplicate poll log", pushes, err)
	}
	call("load", majorLoad(nil))
	pushes, err = f.ra.PollPushes(s)
	if err != nil || len(pushes) != 0 {
		t.Fatal("load replayed log", pushes, err)
	}
	fresh := &message.Session{Account: s.Account, RoleID: s.RoleID, Authenticated: true}
	pushes, err = f.ra.PollPushes(fresh)
	if err != nil || len(pushes) != 0 {
		t.Fatal("unloaded got push", pushes, err)
	}
	s.Account = f.actors[2].Account
	s.RoleID = f.actors[2].ID
	pushes, err = f.ra.PollPushes(s)
	if err != nil || len(pushes) != 0 || s.MajorView != nil {
		t.Fatal("account switch retained view", pushes, err)
	}
}
