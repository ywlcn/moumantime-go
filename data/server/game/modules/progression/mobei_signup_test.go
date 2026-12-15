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

type mobeiFixture struct {
	reopen        func() *message.Registry
	t             *testing.T
	a, b          *storage.Store
	ra, rb        *message.Registry
	now           time.Time
	actors        []*storage.Role
	world, unions string
	initU         func() *storage.Role
	e             *gameplay.Engine
}

func newMobeiFixture(t *testing.T) *mobeiFixture {
	t.Helper()
	f := &mobeiFixture{t: t, now: time.Date(2026, 10, 24, 11, 0, 0, 0, time.FixedZone("server", 28800))}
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
	prefix := fmt.Sprintf("mobei-test-%d", time.Now().UnixNano())
	f.world = "\x00test/" + prefix
	f.unions = f.world + "/unions"
	f.initU = func() *storage.Role {
		return &storage.Role{ID: 9000000026100, Account: f.unions, Attributes: map[string]any{}}
	}
	gids := []int64{100, 100, 200, 300, 400}
	for i := 0; i < 5; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		r, err := f.a.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.Set(1061, 1)
			if i == 4 {
				r.Set(1061, 2)
			}
			r.Set(1052, gids[i])
			r.Set(5001, 1751)
			r.Set(gameplay.Key(2004, 5035), true)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(1024, 1), 102001)
			r.Set(3061, f.now.Unix()-366*86400)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		f.actors = append(f.actors, r)
	}
	_, err = f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
		u := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{}}
		day := (f.now.Unix() + 28800) / 86400
		for i, a := range f.actors {
			g := u.Guilds[gids[i]]
			if g == nil {
				g = &gameplay.UnionData{ID: gids[i], Name: fmt.Sprintf("actual-%d", gids[i]), Flag: 1, Leader: a.ID, Created: f.now.Unix() - 86400*30, BossWeek: (day + 3) / 7, BossWeekDamage: 1000 - gids[i], Members: map[int64]gameplay.UnionMember{}}
				u.Guilds[g.ID] = g
			}
			g.Members[a.ID] = gameplay.UnionMember{ID: a.ID, Account: a.Account, Joined: f.now.Unix() - 86400*3}
		}
		b, er := json.Marshal(u)
		r.Data = map[string]json.RawMessage{"unions": b}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	build := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: f.e, Initialize: user.Initial}}
		m.registerMobeiSignupWorld(reg, f.world, f.unions, f.initU)
		reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
			s.Account = f.actors[0].Account
			s.RoleID = f.actors[0].ID
			s.Authenticated = true
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
		})
		return reg
	}
	f.reopen = func() *message.Registry { return build(open()) }
	f.ra = build(f.a)
	f.rb = build(f.b)
	return f
}
func (f *mobeiFixture) session(i int) *message.Session {
	return &message.Session{Account: f.actors[i].Account, RoleID: f.actors[i].ID, Authenticated: true}
}
func (f *mobeiFixture) call(reg *message.Registry, s *message.Session, op string, data any) message.Result {
	f.t.Helper()
	r, e := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "mobei", Operation: op, Data: data})
	if e != nil {
		f.t.Fatal(e)
	}
	return r
}
func okMobei(t *testing.T, r message.Result) {
	t.Helper()
	if r.Response.Code != nil {
		t.Fatal(r.Response.Code)
	}
}
func TestMobeiSignupPersistenceIdentityAndViews(t *testing.T) {
	f := newMobeiFixture(t)
	a, b, c := f.session(0), f.session(1), f.session(3)
	base := f.call(f.ra, a, "getBaseData", nil)
	okMobei(t, base)
	if f.call(f.ra, a, "getGroupInfo", map[string]any{"groupInfo": map[string]any{"groupType": int64(1), "groupId": int64(999)}}).Response.Code == nil {
		t.Fatal("unknown group accepted")
	}
	v := base.Response.Data.(gameplay.MobeiBase)
	if v.GroupInfo == nil || v.EnemyUnion.UnionID != 200 {
		t.Fatal(v)
	}
	for _, i := range []int{3, 4} {
		q := f.call(f.rb, f.session(i), "getBaseData", nil)
		okMobei(t, q)
		if q.Response.Data.(gameplay.MobeiBase).GroupInfo != nil {
			t.Fatal("odd or foreign paired")
		}
	}
	okMobei(t, f.call(f.ra, a, "enter", nil))
	okMobei(t, f.call(f.rb, b, "enter", nil))
	sameAccount := f.session(0)
	okMobei(t, f.call(f.rb, sameAccount, "enter", nil))
	unentered := f.session(0)
	r := f.call(f.ra, a, "join", map[string]any{"slotTid": int64(101)})
	okMobei(t, r)
	if len(r.BeforeResponse) != 1 {
		t.Fatal("own push missing")
	}
	samePush, se := f.rb.PollPushes(sameAccount)
	if se != nil || len(samePush) != 1 {
		t.Fatal("same account entered session lost update", se)
	}
	p, err := f.rb.PollPushes(b)
	if err != nil || len(p) != 1 || p[0].OpCode != 50350201 {
		t.Fatal(p, err)
	}
	p, err = f.ra.PollPushes(unentered)
	if err != nil || len(p) != 0 {
		t.Fatal("unentered push")
	}
	r = f.call(f.rb, b, "join", map[string]any{"slotTid": int64(101)})
	if r.Response.Code == nil {
		t.Fatal("occupied accepted")
	}
	okMobei(t, f.call(f.rb, b, "join", map[string]any{"slotTid": int64(102)}))
	r = f.call(f.ra, a, "join", map[string]any{"slotTid": int64(201)})
	okMobei(t, r)
	if len(r.BeforeResponse) != 1 || len(r.BeforeResponse[0].Data.(map[string]any)["playerList"].([]gameplay.MobeiPlayer)) != 2 {
		t.Fatal("must include unseen peer plus move", r.BeforeResponse)
	}
	r = f.call(f.ra, a, "leave", nil)
	okMobei(t, r)
	if len(r.BeforeResponse) != 1 || r.BeforeResponse[0].OpCode != 50350202 {
		t.Fatal(r)
	}
	r = f.call(f.ra, a, "leave", nil)
	okMobei(t, r)
	if len(r.BeforeResponse) != 0 {
		t.Fatal("duplicate deletion")
	}
	if f.call(f.ra, c, "join", map[string]any{"slotTid": int64(103)}).Response.Code == nil {
		t.Fatal("unpaired joined")
	}
	// Same socket re-login to same identity clears its page generation.
	_, err = f.ra.Dispatch(a, proto.Request{Module: "user", Operation: "login", Sequence: 2})
	if err != nil || a.MobeiView != nil {
		t.Fatal("login retained baseline")
	}
	fresh := f.session(1)
	f.rb = f.reopen()
	r = f.call(f.rb, fresh, "getSelfTeam", nil)
	okMobei(t, r)
	if len(r.Response.Data.(map[string]any)["playerList"].([]gameplay.MobeiPlayer)) != 1 {
		t.Fatal("persistent roster missing")
	}
	// Removing/rejoining with a new Joined generation cannot inherit enrollment.
	_, err = f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
		u, er := gameplay.ReadUnions(r)
		if er != nil {
			return er
		}
		m := u.Guilds[100].Members[f.actors[1].ID]
		m.Joined = f.now.Unix()
		u.Guilds[100].Members[m.ID] = m
		raw, er := json.Marshal(u)
		r.Data["unions"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.rb, b, "join", map[string]any{"slotTid": int64(102)}).Response.Code == nil {
		t.Fatal("rejoin retained qualification")
	}
	p, err = f.rb.PollPushes(b)
	if err != nil || len(p) > 0 || b.MobeiView != nil {
		t.Fatal("stale view")
	}
	f.now = f.now.Add(7 * time.Hour)
	r = f.call(f.ra, f.session(0), "getBaseData", nil)
	okMobei(t, r)
	if r.Response.Data.(gameplay.MobeiBase).GroupInfo == nil {
		t.Fatal("real combat group missing")
	}
	okMobei(t, f.call(f.ra, f.session(0), "enter", nil))
	f.now = f.now.Add(17 * time.Hour)
	r = f.call(f.ra, f.session(0), "getSelfTeam", nil)
	okMobei(t, r)
	if len(r.Response.Data.(map[string]any)["playerList"].([]gameplay.MobeiPlayer)) != 0 {
		t.Fatal("old day leaked")
	}
}
func TestMobeiSignupConcurrentSlotAndEnter(t *testing.T) {
	f := newMobeiFixture(t)
	okMobei(t, f.call(f.ra, f.session(0), "getBaseData", nil))
	var wg sync.WaitGroup
	codes := make(chan bool, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := f.ra
			if i == 1 {
				reg = f.rb
			}
			r, e := reg.Dispatch(f.session(i), proto.Request{Sequence: 1, Module: "mobei", Operation: "join", Data: map[string]any{"slotTid": int64(101)}})
			codes <- e == nil && r.Response.Code == nil
		}(i)
	}
	wg.Wait()
	close(codes)
	n := 0
	for ok := range codes {
		if ok {
			n++
		}
	}
	if n != 1 {
		t.Fatal("slot atomicity", n)
	}
	// Baseline from an earlier enter catches a later committed mutation on poll.
	s := f.session(0)
	okMobei(t, f.call(f.ra, s, "enter", nil))
	okMobei(t, f.call(f.rb, f.session(1), "join", map[string]any{"slotTid": int64(102)}))
	p, e := f.ra.PollPushes(s)
	if e != nil || len(p) != 1 {
		t.Fatal(p, e)
	}
	for i := 0; i < 3; i++ {
		observer := f.session(0)
		target := int64(201 + i)
		start := make(chan struct{})
		results := make(chan error, 2)
		var racing sync.WaitGroup
		racing.Add(2)
		go func() {
			defer racing.Done()
			<-start
			r, er := f.ra.Dispatch(observer, proto.Request{Sequence: 11, Module: "mobei", Operation: "enter"})
			if er == nil && r.Response.Code != nil {
				er = fmt.Errorf("enter refused: %v", r.Response.Code)
			}
			results <- er
		}()
		go func() {
			defer racing.Done()
			<-start
			r, er := f.rb.Dispatch(f.session(1), proto.Request{Sequence: 12, Module: "mobei", Operation: "join", Data: map[string]any{"slotTid": target}})
			if er == nil && r.Response.Code != nil {
				er = fmt.Errorf("join refused: %v", r.Response.Code)
			}
			results <- er
		}()
		close(start)
		racing.Wait()
		close(results)
		for er := range results {
			if er != nil {
				t.Fatal(er)
			}
		}
		if _, er := f.ra.PollPushes(observer); er != nil {
			t.Fatal(er)
		}
		if observer.MobeiView.Known[f.actors[1].ID].SlotTid != target {
			t.Fatal("enter/join race lost final slot")
		}
	}
}
func TestMobeiSignupWebSocketOrderAndWire(t *testing.T) {
	f := newMobeiFixture(t)
	srv := httptest.NewServer(&gateway.Gateway{Registry: f.ra})
	defer srv.Close()
	ws, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	if e != nil {
		t.Fatal(e)
	}
	defer ws.Close()
	frames := []any{}
	binaryFrames := []string{}
	send := func(v any) {
		t.Helper()
		if q, ok := v.(proto.Request); ok {
			v = map[string]any{"": q.Sequence, "mod": q.Module, "op": q.Operation, "data": q.Data}
		}
		b, e := msgpack.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = ws.WriteMessage(websocket.BinaryMessage, b); e != nil {
			t.Fatal(e)
		}
	}
	read := func() map[string]any {
		t.Helper()
		ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, b, e := ws.ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		var m map[string]any
		if e = msgpack.Unmarshal(b, &m); e != nil {
			t.Fatal(e)
		}
		frames = append(frames, m)
		binaryFrames = append(binaryFrames, base64.StdEncoding.EncodeToString(b))
		return m
	}
	request := func(n int, op string, data any) {
		send(proto.Request{Sequence: int64(n), Module: "mobei", Operation: op, Data: data})
	}
	send(proto.Request{Sequence: 1, Module: "user", Operation: "login"})
	read()
	request(2, "getGroupInfo", nil)
	read()
	request(3, "getBaseData", nil)
	read()
	request(4, "enter", nil)
	read()
	request(5, "join", map[string]any{"slotTid": 101})
	p := read()
	if gameplayNumber(p["opCode"]) != 50350201 {
		t.Fatal("push must precede response", p)
	}
	r := read()
	if gameplayNumber(r[""]) != 5 {
		t.Fatal(r)
	}
	request(6, "leave", nil)
	p = read()
	if gameplayNumber(p["opCode"]) != 50350202 {
		t.Fatal(p)
	}
	read()
	request(7, "leave", nil)
	r = read()
	if gameplayNumber(r[""]) != 7 {
		t.Fatal("duplicate delete", r)
	}
	request(8, "join", map[string]any{"slotTid": 999999})
	r = read()
	if r["code"] == nil {
		t.Fatal("invalid accepted")
	}
	request(9, "getSelfTeam", nil)
	r = read()
	if gameplayNumber(r[""]) != 9 {
		t.Fatal("connection died")
	}
	_, e = f.a.Transaction(f.actors[0].Account, func() *storage.Role { return user.Initial(f.actors[0].Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5035), false); return nil })
	if e != nil {
		t.Fatal(e)
	}
	request(10, "enter", nil)
	r = read()
	if r["code"] == nil {
		t.Fatal("locked enter succeeded")
	}
	if path := os.Getenv("MOBEI_WIRE_OUT"); path != "" {
		b, e := json.MarshalIndent(frames, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
		b, e = json.Marshal(binaryFrames)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path+".binary.json", b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestMobeiSignupFreezeRollbackAndAudit(t *testing.T) {
	f := newMobeiFixture(t)
	s := f.session(0)
	_, err := f.a.Transaction(s.Account, func() *storage.Role { return user.Initial(s.Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(1024, 1), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.ra, s, "join", map[string]any{"slotTid": int64(101)}).Response.Code == nil {
		t.Fatal("empty formation accepted")
	}
	shared, err := f.a.LoadOrCreate(f.world, func() *storage.Role { return &storage.Role{Account: f.world, Attributes: map[string]any{}} })
	if err != nil {
		t.Fatal(err)
	}
	if len(shared.Data[gameplay.MobeiSignupKey]) != 0 {
		t.Fatal("refused first join persisted partial pairing")
	}
	_, err = f.a.Transaction(s.Account, func() *storage.Role { return user.Initial(s.Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(1024, 1), 102001); return nil })
	if err != nil {
		t.Fatal(err)
	}
	okMobei(t, f.call(f.ra, s, "join", map[string]any{"slotTid": int64(101)}))
	_, err = f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
		u, e := gameplay.ReadUnions(r)
		if e != nil {
			return e
		}
		u.Guilds[300].BossWeekDamage = 99999
		u.Guilds[400].BossWeekDamage = 99998
		raw, e := json.Marshal(u)
		r.Data["unions"] = raw
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.a.Transaction(f.actors[4].Account, func() *storage.Role { return user.Initial(f.actors[4].Account) }, func(r *storage.Role) error { r.Set(1061, 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	b := f.call(f.rb, s, "getBaseData", nil)
	okMobei(t, b)
	if b.Response.Data.(gameplay.MobeiBase).EnemyUnion.UnionID != 200 {
		t.Fatal("frozen pairs reordered")
	}
	b = f.call(f.rb, f.session(4), "getBaseData", nil)
	okMobei(t, b)
	if b.Response.Data.(gameplay.MobeiBase).GroupInfo != nil {
		t.Fatal("new qualified guild inserted into frozen day")
	}
	oldDay := (f.now.Unix() + 28800) / 86400
	f.now = f.now.Add(24 * time.Hour)
	okMobei(t, f.call(f.ra, s, "getBaseData", nil))
	shared, err = f.b.LoadOrCreate(f.world, func() *storage.Role { return &storage.Role{Account: f.world, Attributes: map[string]any{}} })
	if err != nil {
		t.Fatal(err)
	}
	var w gameplay.MobeiWorld
	if err = json.Unmarshal(shared.Data[gameplay.MobeiSignupKey], &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Days) != 2 || len(w.Days[fmt.Sprintf("1:%d", oldDay)].Unions[100].Players) != 1 {
		t.Fatal("historical signup audit lost")
	}
}
func gameplayNumber(v any) int64 { n, _ := message.Integer(v); return n }

func TestMobeiSignupQualificationAndCapacity(t *testing.T) {
	f := newMobeiFixture(t)
	s := f.session(0)
	change := func(fn func(*storage.Role)) {
		t.Helper()
		_, err := f.a.Transaction(s.Account, func() *storage.Role { return user.Initial(s.Account) }, func(r *storage.Role) error { fn(r); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	change(func(r *storage.Role) { r.Set(1061, 0) })
	if f.call(f.ra, s, "getBaseData", nil).Response.Code == nil {
		t.Fatal("zero server accepted")
	}
	change(func(r *storage.Role) { r.Set(1061, 1); r.Set(gameplay.Key(2004, 5035), false) })
	if f.call(f.ra, s, "getBaseData", nil).Response.Code == nil {
		t.Fatal("locked module accepted")
	}
	change(func(r *storage.Role) { r.Set(gameplay.Key(2004, 5035), true) })
	okMobei(t, f.call(f.ra, s, "enter", nil))
	change(func(r *storage.Role) { r.Set(gameplay.Key(1024, 2), 102001) })
	if f.call(f.ra, s, "join", map[string]any{"slotTid": int64(101)}).Response.Code == nil {
		t.Fatal("duplicate giant accepted")
	}
	change(func(r *storage.Role) { r.Set(gameplay.Key(1024, 2), 0) })
	// 101 real members must pass bounded lookup, not fail with the storage API's
	// >100 ID error. Above 128 atomic participants must refuse, not truncate.
	add := func(count int) {
		t.Helper()
		newMembers := []gameplay.UnionMember{}
		for i := 0; i < count; i++ {
			account := fmt.Sprintf("%s-extra-%d", s.Account, i)
			r, err := f.a.LoadOrCreate(account, func() *storage.Role {
				return &storage.Role{ID: user.Initial(account).ID, Account: account, Attributes: map[string]any{}}
			})
			if err != nil {
				t.Fatal(err)
			}
			newMembers = append(newMembers, gameplay.UnionMember{ID: r.ID, Account: account, Joined: f.now.Unix() - 86400*3})
		}
		_, err := f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
			u, e := gameplay.ReadUnions(r)
			if e != nil {
				return e
			}
			for _, m := range newMembers {
				u.Guilds[100].Members[m.ID] = m
			}
			raw, e := json.Marshal(u)
			r.Data["unions"] = raw
			return e
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	clearWorld := func() {
		_, err := f.a.Transaction(f.world, func() *storage.Role { return &storage.Role{Account: f.world, Attributes: map[string]any{}} }, func(r *storage.Role) error { delete(r.Data, gameplay.MobeiSignupKey); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	clearWorld()
	add(100)
	okMobei(t, f.call(f.ra, s, "getBaseData", nil))
	if _, err := f.ra.PollPushes(s); err != nil {
		t.Fatal("101-member poll disconnected", err)
	}
	add(124)
	clearWorld()
	if f.call(f.ra, s, "getBaseData", nil).Response.Code == nil {
		t.Fatal("oversized atomic set accepted")
	}
	p, err := f.ra.PollPushes(s)
	if err != nil || len(p) != 0 || s.MobeiView != nil {
		t.Fatal("capacity poll must invalidate without disconnect", err)
	}
}
