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

func TestRelativesWebSocketOriginalConsumerFrames(t *testing.T) {
	f := newRelativeFixture(t)
	code := f.code(0)
	f.reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		i, ok := message.Integer(q.Data)
		if !ok || i < 0 || i > 1 {
			return message.Result{}, fmt.Errorf("invalid fixture actor")
		}
		s.Account = f.roles[i].Account
		s.RoleID = f.roles[i].ID
		s.Authenticated = true
		snap, err := gameplay.RelativesSnapshot(f.load(int(i)))
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"roleId": s.RoleID}}, BeforeResponse: []proto.Push{{Sequence: -3, OpCode: 218000, Data: snap}}}, err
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
	call := func(ws *websocket.Conn, n int64, mod, op string, data any, want bool) map[string]any {
		buf, _ := msgpack.Marshal(map[string]any{"": n, "mod": mod, "op": op, "data": data})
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
			if seq, ok := message.Integer(frame[""]); ok && seq == n {
				if (frame["code"] == nil) != want {
					t.Fatal(frame)
				}
				return frame
			}
		}
	}
	ws := connect()
	call(ws, 101, "user", "login", int64(1), true)
	call(ws, 102, "relatives", "bind", relativeBind(code), true)
	call(ws, 103, "relatives", "getReward", nil, true)
	call(ws, 104, "relatives", "getReward", nil, false)
	call(ws, 105, "relatives", "generate", nil, true)
	ws.Close()
	ws = connect()
	call(ws, 201, "user", "login", int64(0), true)
	call(ws, 202, "relatives", "apply", nil, true)
	call(ws, 203, "relatives", "apply", nil, false)
	call(ws, 204, "relatives", "generate", nil, true)
	// Controlled isolated prerequisite; reward and inventory are produced by the real route.
	f.mutate(0, func(r *storage.Role) error {
		s, _ := gameplay.ReadRelatives(r)
		s.Relatives[0].Words = nil
		for _, v := range f.e.Config.Get("RelativeKizuna", 1).A("kizuna") {
			s.Relatives[0].Words = append(s.Relatives[0].Words, gameconfig.Number(v))
		}
		buf, _ := json.Marshal(s)
		r.Data[gameplay.RelativesKey] = buf
		return nil
	})
	call(ws, 205, "relatives", "kizuna", map[string]any{"tid": int64(1)}, true)
	call(ws, 206, "relatives", "kizuna", map[string]any{"tid": int64(1)}, false)
	ws.Close()
	f.store.Close()
	var reopenErr error
	f.store, reopenErr = storage.New(f.dir)
	if reopenErr != nil {
		t.Fatal(reopenErr)
	}
	f.ctx.Store = f.store
	ws = connect()
	call(ws, 207, "user", "login", int64(0), true)
	call(ws, 208, "relatives", "kizuna", map[string]any{"tid": int64(1)}, false)
	if gameplay.Get(f.load(0), gameplay.Key(13005, 134037)) != 1 {
		t.Fatal("emote lost on reopen")
	}
	if out := os.Getenv("RELATIVES_BINARY_OUT"); out != "" {
		buf, _ := json.Marshal(frames)
		if err := os.WriteFile(out, buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

type relativeFixture struct {
	t     *testing.T
	store *storage.Store
	ctx   *message.Context
	reg   *message.Registry
	e     *gameplay.Engine
	roles []*storage.Role
	dir   string
	now   time.Time
}

func newRelativeFixture(t *testing.T) *relativeFixture {
	t.Helper()
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	f := &relativeFixture{t: t, dir: t.TempDir(), now: time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)}
	f.e = &gameplay.Engine{Config: cfg, Now: func() time.Time { return f.now }}
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.store.Close() })
	for i := 0; i < 4; i++ {
		a := fmt.Sprintf("relative-fixture-%d", i)
		r, er := f.store.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error {
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 5777), true)
			r.Set(7001, fmt.Sprintf("亲族%d", i))
			r.Set(4003, 1)
			r.Set(5003, 1)
			r.Set(3003, 1)
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		f.roles = append(f.roles, r)
	}
	f.setup()
	return f
}
func (f *relativeFixture) setup() {
	f.ctx = &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}
	f.reg = message.NewRegistry()
	m := &Module{Context: f.ctx}
	m.registerRelatives(f.reg)
	m.registerBuildSettings(f.reg)
}
func (f *relativeFixture) session(i int) *message.Session {
	return &message.Session{Account: f.roles[i].Account, RoleID: f.roles[i].ID, Authenticated: true}
}
func (f *relativeFixture) call(i int, op string, args any) message.Result {
	f.t.Helper()
	r, err := f.reg.Dispatch(f.session(i), proto.Request{Sequence: 1, Module: "relatives", Operation: op, Data: args})
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func (f *relativeFixture) load(i int) *storage.Role {
	f.t.Helper()
	r, err := f.store.LoadOrCreate(f.roles[i].Account, func() *storage.Role { return nil })
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func (f *relativeFixture) mutate(i int, fn func(*storage.Role) error) {
	f.t.Helper()
	_, err := f.store.Transaction(f.roles[i].Account, func() *storage.Role { return nil }, fn)
	if err != nil {
		f.t.Fatal(err)
	}
}
func relativeOK(t *testing.T, r message.Result) map[string]any {
	t.Helper()
	if r.Response.Code != nil {
		t.Fatal(r.Response.Code)
	}
	return r.Response.Data.(map[string]any)
}
func relativeBind(code string) map[string]any {
	return map[string]any{"code": code, "wechatName": "untrusted", "wechatAvatar": "https://invalid.example/avatar"}
}
func (f *relativeFixture) code(i int) string {
	return relativeOK(f.t, f.call(i, "generate", nil))["code"].(string)
}

func TestRelativesRealBindingApplyReopenAndFreshPush(t *testing.T) {
	f := newRelativeFixture(t)
	code := f.code(0)
	ranked, rankErr := f.store.RankingRoles()
	if rankErr != nil {
		t.Fatal(rankErr)
	}
	if len(ranked) != len(f.roles) {
		t.Fatal("system code ledger entered rankings", len(ranked))
	}
	if f.code(0) != code {
		t.Fatal("code changed")
	}
	parsed := relativeOK(t, f.call(1, "parseCode", map[string]any{"code": code}))
	if parsed["playerId"] != f.roles[0].ID {
		t.Fatal(parsed)
	}
	relativeOK(t, f.call(1, "onlyBind", relativeBind(code)))
	a, _ := gameplay.ReadRelatives(f.load(0))
	b, _ := gameplay.ReadRelatives(f.load(1))
	if len(a.Wait) != 1 || len(a.Relatives) != 0 || len(b.Joined) != 1 || b.Bound || len(b.Wait) != 0 {
		t.Fatal("binding direction/first reward")
	}
	rel := a.Wait[0]
	if rel.Name != "亲族1" || rel.PlayerID != f.roles[1].ID || rel.WechatAvatar != "" || rel.WechatName != "" || len(rel.Words) != 4 {
		t.Fatal(rel)
	}
	if f.call(1, "bind", relativeBind(code)).Response.Code == nil || f.call(0, "bind", relativeBind(code)).Response.Code == nil {
		t.Fatal("duplicate/self accepted")
	}
	result := relativeOK(t, f.call(0, "apply", nil))
	if len(result["relatives"].(map[string]any)["relatives"].([]gameplay.Relative)) != 1 {
		t.Fatal(result)
	}
	if f.call(0, "apply", nil).Response.Code == nil {
		t.Fatal("empty apply success")
	}
	// Previously queued wait push must be rebuilt after apply.
	pushes := f.ctx.Drain(f.session(0))
	if len(pushes) == 0 {
		t.Fatal("no peer notice")
	}
	for _, p := range pushes {
		if p.OpCode == 218000 {
			snap := p.Data.(map[string]any)
			if len(snap["wait"].([]gameplay.Relative)) != 0 || len(snap["relatives"].([]gameplay.Relative)) != 1 {
				t.Fatal("stale snapshot")
			}
		}
	}
	f.store.Close()
	var err error
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.setup()
	if f.code(0) != code {
		t.Fatal("reopen code")
	}
	a, _ = gameplay.ReadRelatives(f.load(0))
	before, _ := json.Marshal(rel)
	after, _ := json.Marshal(a.Relatives[0])
	if string(before) != string(after) {
		t.Fatal("reopen rerolled relative")
	}
	if out := os.Getenv("RELATIVES_WIRE_OUT"); out != "" {
		buf, _ := json.Marshal(result)
		if err = os.WriteFile(out, buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func TestRelativesConcurrentRewardRollbackAndKizuna(t *testing.T) {
	f := newRelativeFixture(t)
	code := f.code(0)
	if f.call(1, "getReward", nil).Response.Code == nil {
		t.Fatal("unbound reward")
	}
	relativeOK(t, f.call(1, "bind", relativeBind(code)))
	before := gameplay.Get(f.load(1), gameplay.Key(13005, 101000))
	var wg sync.WaitGroup
	wins := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := f.reg.Dispatch(f.session(1), proto.Request{Sequence: 1, Module: "relatives", Operation: "getReward"})
			wins <- err == nil && r.Response.Code == nil
		}()
	}
	wg.Wait()
	close(wins)
	n := 0
	for ok := range wins {
		if ok {
			n++
		}
	}
	if n != 1 || gameplay.Get(f.load(1), gameplay.Key(13005, 101000))-before != 100 {
		t.Fatal("double first reward", n)
	}
	// Failure after first configured grant must roll back currency and claimed flag.
	relativeOK(t, f.call(2, "bind", relativeBind(code)))
	old := f.e.Config.Constants["RELATIVE_FIRST_BIND_ITEMS"]
	f.e.Config.Constants["RELATIVE_FIRST_BIND_ITEMS"] = []any{int64(101000), int64(999999999), int64(110130)}
	raw, _ := json.Marshal(f.load(2))
	if f.call(2, "getReward", nil).Response.Code == nil {
		t.Fatal("invalid config granted")
	}
	now, _ := json.Marshal(f.load(2))
	if string(raw) != string(now) {
		t.Fatal("partial reward persisted")
	}
	f.e.Config.Constants["RELATIVE_FIRST_BIND_ITEMS"] = old
	if f.call(0, "kizuna", map[string]any{"tid": int64(1)}).Response.Code == nil {
		t.Fatal("uncollected kizuna")
	}
	relativeOK(t, f.call(0, "apply", nil))
	f.mutate(0, func(r *storage.Role) error {
		s, _ := gameplay.ReadRelatives(r)
		s.Relatives[0].Words = nil
		for _, v := range f.e.Config.Get("RelativeKizuna", 1).A("kizuna") {
			s.Relatives[0].Words = append(s.Relatives[0].Words, gameconfig.Number(v))
		}
		buf, _ := json.Marshal(s)
		r.Data[gameplay.RelativesKey] = buf
		return nil
	})
	award := relativeOK(t, f.call(0, "kizuna", map[string]any{"tid": int64(1)}))["awardData"].(*gameplay.Award)
	if len(award.IDs) != 1 || award.IDs[0] != gameplay.Key(13005, 134037) || award.Counts[0] != 1 {
		t.Fatal(award)
	}
	if f.call(0, "kizuna", map[string]any{"tid": int64(1)}).Response.Code == nil {
		t.Fatal("double kizuna")
	}
}
func TestRelativesIdentityAndValidation(t *testing.T) {
	f := newRelativeFixture(t)
	code := f.code(0)
	for _, bad := range []map[string]any{{"code": code}, {"code": code, "wechatName": 1, "wechatAvatar": ""}, {"code": code, "wechatName": "", "wechatAvatar": "", "extra": 1}} {
		if f.call(1, "bind", bad).Response.Code == nil {
			t.Fatal("bad bind", bad)
		}
	}
	f.mutate(0, func(r *storage.Role) error { r.ID++; return nil })
	if f.call(1, "bind", relativeBind(code)).Response.Code == nil || f.call(1, "parseCode", map[string]any{"code": code}).Response.Code == nil {
		t.Fatal("identity reused")
	}
	f.mutate(0, func(r *storage.Role) error { r.ID = f.roles[0].ID; r.Set(1061, 2); return nil })
	if f.call(1, "bind", relativeBind(code)).Response.Code == nil {
		t.Fatal("cross server")
	}
	f.mutate(0, func(r *storage.Role) error { r.Set(1061, 1); return nil })
	f.mutate(1, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5777), false); return nil })
	if f.call(1, "bind", relativeBind(code)).Response.Code == nil {
		t.Fatal("locked bind")
	}
}

func TestRelativesConcurrentBindCapacityAndOwnedEmote(t *testing.T) {
	f := newRelativeFixture(t)
	code := f.code(0)
	var wg sync.WaitGroup
	wins := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := f.reg.Dispatch(f.session(1), proto.Request{Sequence: 1, Module: "relatives", Operation: "bind", Data: relativeBind(code)})
			wins <- err == nil && out.Response.Code == nil
		}()
	}
	wg.Wait()
	close(wins)
	n := 0
	for ok := range wins {
		if ok {
			n++
		}
	}
	s, _ := gameplay.ReadRelatives(f.load(0))
	if n != 1 || len(s.Wait) != 1 || s.Sequence != 1 {
		t.Fatal("concurrent bind duplicated", n, s.Sequence)
	}
	// Fill using actual bind producer, not synthesized Received/Wait records.
	for i := 0; i < 50; i++ {
		a := fmt.Sprintf("capacity-%d", i)
		r, err := f.store.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error { r.Set(1061, 1); r.Set(gameplay.Key(2004, 5777), true); return nil })
		if err != nil {
			t.Fatal(err)
		}
		f.roles = append(f.roles, r)
		out := f.call(len(f.roles)-1, "bind", relativeBind(code))
		if (out.Response.Code == nil) != (i < 49) {
			t.Fatal("capacity boundary", i, out.Response.Code)
		}
	}
	s, _ = gameplay.ReadRelatives(f.load(0))
	if len(s.Received) != 50 || len(s.Wait) != 50 || s.Sequence != 50 {
		t.Fatal("capacity state", len(s.Received), len(s.Wait), s.Sequence)
	}
	relativeOK(t, f.call(0, "apply", nil))
	f.mutate(0, func(r *storage.Role) error {
		s, _ := gameplay.ReadRelatives(r)
		s.Relatives[0].Words = nil
		for _, v := range f.e.Config.Get("RelativeKizuna", 1).A("kizuna") {
			s.Relatives[0].Words = append(s.Relatives[0].Words, gameconfig.Number(v))
		}
		buf, _ := json.Marshal(s)
		r.Data[gameplay.RelativesKey] = buf
		r.Set(gameplay.Key(13005, 134037), 1)
		r.Set(gameplay.Key(2005, 134037), 1)
		return nil
	})
	before, _ := json.Marshal(f.load(0))
	if f.call(0, "kizuna", map[string]any{"tid": int64(1)}).Response.Code == nil {
		t.Fatal("already owned emote granted")
	}
	after, _ := json.Marshal(f.load(0))
	if string(before) != string(after) {
		t.Fatal("owned refusal changed state")
	}
}
func TestRelativesProductionSeatsAutoAndOldSettlement(t *testing.T) {
	f := newRelativeFixture(t)
	code := f.code(0)
	relativeOK(t, f.call(1, "bind", relativeBind(code)))
	relativeOK(t, f.call(0, "apply", nil))
	f.mutate(0, func(r *storage.Role) error {
		r.Set(gameplay.Key(3020, 401), 1)
		r.Set(gameplay.Key(2020, 401), 1)
		r.Set(gameplay.Key(11020, 101), 1)
		return f.e.Sync(r)
	})
	before := gameplay.Get(f.load(0), gameplay.Key(7020, 401))
	relativeOK(t, f.call(0, "appoint", map[string]any{"relativeId": int64(1), "buildTid": int64(401)}))
	r := f.load(0)
	after := gameplay.Get(r, gameplay.Key(7020, 401))
	if after <= before {
		t.Fatal("relative production unchanged", before, after)
	}
	f.now = f.now.Add(60 * time.Second)
	res := f.e.Config.Get("Build", 401).N("res_tid")
	balance := gameplay.Get(r, gameplay.Key(13005, res))
	relativeOK(t, f.call(0, "appoint", map[string]any{"relativeId": int64(1), "buildTid": int64(0)}))
	r = f.load(0)
	if gameplay.Get(r, gameplay.Key(13005, res)) <= balance || gameplay.Get(r, gameplay.Key(7020, 401)) != before {
		t.Fatal("old production not settled/removal rate")
	}
	call := func(data map[string]any) message.Result {
		out, err := f.reg.Dispatch(f.session(0), proto.Request{Sequence: 1, Module: "build", Operation: "autoAppoint", Data: data})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	layout := func(rs map[string]any) map[string]any {
		return map[string]any{"remove": false, "giants": map[string]any{}, "embassies": map[string]any{}, "relatives": rs}
	}
	relativeOK(t, call(layout(map[string]any{"1": int64(401)})))
	if gameplay.Get(f.load(0), gameplay.Key(14022, 1)) != 401 {
		t.Fatal("auto missing")
	}
	old, _ := json.Marshal(f.load(0))
	if call(layout(map[string]any{"2": int64(401)})).Response.Code == nil {
		t.Fatal("unknown relative")
	}
	cur, _ := json.Marshal(f.load(0))
	if string(old) != string(cur) {
		t.Fatal("auto refusal partially cleared")
	}
	relativeOK(t, call(map[string]any{"remove": true}))
	if gameplay.Get(f.load(0), gameplay.Key(14022, 1)) != 0 {
		t.Fatal("auto remove")
	}
}

func TestRelativesSharedSeatAllWorkerKinds(t *testing.T) {
	f := newRelativeFixture(t)
	relativeOK(t, f.call(1, "bind", relativeBind(f.code(0))))
	relativeOK(t, f.call(0, "apply", nil))
	var giant int64
	for _, g := range f.e.Config.Tables["Giant"] {
		if g.N("build") == 401 {
			giant = g.N("tid")
			break
		}
	}
	if giant == 0 {
		t.Fatal("missing worker")
	}
	f.mutate(0, func(r *storage.Role) error {
		r.Set(gameplay.Key(3020, 401), 1)
		r.Set(gameplay.Key(2020, 401), 1)
		r.Set(gameplay.Key(11020, 101), 1)
		r.Set(gameplay.Key(1022, giant), 1)
		r.Set(gameplay.Key(2022, giant), 1)
		r.Set(gameplay.Key(8022, giant), 101)
		r.Set(gameplay.Key(2004, 5032), 1)
		s, _ := gameplay.ReadEmbassy(r)
		for i := int64(1); i <= 2; i++ {
			s.Unlocked[i] = true
			s.Relations[200+i] = gameplay.EmbassyRelation{Peer: 200 + i, Seat: i, Giant: gameplay.EmbassyGiant{ID: giant, Skin: 101, Work: 1}}
		}
		buf, _ := json.Marshal(s)
		r.Data["embassy"] = buf
		return f.e.Sync(r)
	})
	envoy := int64(1000000) + giant
	workers := []int64{1, giant, envoy}
	appoint := func(r *storage.Role, id, build int64) error {
		if id == 1 {
			return f.e.AppointRelative(r, id, build)
		}
		return f.e.Appoint(r, id, build)
	}
	for _, first := range workers {
		for _, second := range workers {
			if first == second {
				continue
			}
			_, err := f.store.Transaction(f.roles[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error {
				for _, id := range workers {
					r.Set(gameplay.Key(14022, id), 0)
				}
				if err := appoint(r, first, 401); err != nil {
					return err
				}
				if err := appoint(r, second, 401); !gameplay.IsRefusal(err) {
					t.Fatalf("seat admitted %d after %d: %v", second, first, err)
				}
				if err := appoint(r, first, 0); err != nil {
					return err
				}
				return appoint(r, second, 401)
			})
			if err != nil {
				t.Fatal(first, second, err)
			}
		}
	}
	old, _ := json.Marshal(f.load(0))
	out, err := f.reg.Dispatch(f.session(0), proto.Request{Sequence: 1, Module: "build", Operation: "autoAppoint", Data: map[string]any{"remove": false, "giants": map[string]any{fmt.Sprint(giant): int64(401)}, "embassies": map[string]any{}, "relatives": map[string]any{"1": int64(401)}}})
	if err != nil || out.Response.Code == nil {
		t.Fatal("overfull auto accepted", err, out.Response.Code)
	}
	after, _ := json.Marshal(f.load(0))
	if string(old) != string(after) {
		t.Fatal("overfull auto partial write")
	}
}
