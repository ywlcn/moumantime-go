package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"math"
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

func TestAstrologyWebSocketFrames(t *testing.T) {
	f := newAstrologyFixture(t)
	f.reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Account = f.s.Account
		s.RoleID = f.s.RoleID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: f.reg})
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	frames := []string{}
	call := func(seq int64, mod, op string, data any, want bool) {
		buf, _ := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if err := ws.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			t.Fatal(err)
		}
		for {
			ws.SetReadDeadline(time.Now().Add(10 * time.Second))
			_, buf, err = ws.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, base64.StdEncoding.EncodeToString(buf))
			var frame map[string]any
			if err = msgpack.Unmarshal(buf, &frame); err != nil {
				t.Fatal(err)
			}
			if n, _ := message.Integer(frame[""]); n == seq {
				if (frame["code"] == nil) != want {
					t.Fatal(frame)
				}
				break
			}
		}
	}
	call(1, "user", "login", nil, true)
	call(2, "astrology", "enter", nil, true)
	call(3, "astrology", "setUnlockPlay", map[string]any{"astrologyIdList": []any{int64(174001)}}, true)
	call(4, "astrology", "draw", map[string]any{"count": int64(1)}, true)
	call(5, "astrology", "levelUpSkill", map[string]any{"astrologyId": int64(174001), "skillId": int64(1)}, true)
	call(6, "astrology", "targetedDraw", map[string]any{"astrologyId": int64(174001), "count": int64(1)}, false)
	call(7, "astrology", "enter", nil, true)
	if out := os.Getenv("ASTROLOGY_WIRE_OUT"); out != "" {
		buf, _ := json.Marshal(frames)
		if err = os.WriteFile(out, buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

type astrologyFixture struct {
	store *storage.Store
	e     *gameplay.Engine
	reg   *message.Registry
	s     *message.Session
	dir   string
	now   time.Time
	t     *testing.T
}

func newAstrologyFixture(t *testing.T) *astrologyFixture {
	t.Helper()
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	f := &astrologyFixture{t: t, dir: t.TempDir(), now: time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)}
	f.e = &gameplay.Engine{Config: cfg, Now: func() time.Time { return f.now }}
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.store.Close() })
	r, err := f.store.Transaction("astrology-isolated", func() *storage.Role { return user.Initial("astrology-isolated") }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5932), 1); r.Set(1061, 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	f.s = &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	f.setup()
	return f
}
func (f *astrologyFixture) setup() {
	f.reg = message.NewRegistry()
	(&Module{Context: &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}}).registerAstrology(f.reg)
}
func (f *astrologyFixture) call(op string, data any) message.Result {
	f.t.Helper()
	r, err := f.reg.Dispatch(f.s, proto.Request{Sequence: 1, Module: "astrology", Operation: op, Data: data})
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func (f *astrologyFixture) load() *storage.Role {
	f.t.Helper()
	r, err := f.store.LoadOrCreate(f.s.Account, func() *storage.Role { return nil })
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func (f *astrologyFixture) mutate(fn func(*storage.Role) error) {
	f.t.Helper()
	_, err := f.store.Transaction(f.s.Account, func() *storage.Role { return nil }, fn)
	if err != nil {
		f.t.Fatal(err)
	}
}
func astrologyOK(t *testing.T, r message.Result) any {
	t.Helper()
	if r.Response.Code != nil {
		t.Fatal(r.Response.Code)
	}
	return r.Response.Data
}

func TestAstrologyEntryDrawSkillPersisted(t *testing.T) {
	f := newAstrologyFixture(t)
	first := f.e.Config.Constants.N("ASTROLOGY_FIRST")
	entry := astrologyOK(t, f.call("enter", nil)).(map[string]any)
	if len(entry["newlyUnlockedIdList"].([]int64)) != 1 {
		t.Fatal(entry)
	}
	r := f.load()
	owned := 0
	for _, row := range f.e.Config.Tables["Astrology"] {
		if gameplay.Get(r, gameplay.Key(1320, row.N("tid"))) > 0 {
			owned++
		}
	}
	if owned != 1 {
		t.Fatal("opened unrelated998 astrology", owned)
	}
	if f.call("setUnlockPlay", map[string]any{"astrologyIdList": []any{int64(174501)}}).Response.Code == nil {
		t.Fatal("unowned acknowledgement")
	}
	astrologyOK(t, f.call("setUnlockPlay", map[string]any{"astrologyIdList": []any{first}}))
	astrologyOK(t, f.call("setUnlockPlay", map[string]any{"astrologyIdList": []any{first}}))
	var results []any
	for i := 0; i < 10; i++ {
		out := astrologyOK(t, f.call("draw", map[string]any{"count": int64(1)})).(*gameplay.AstrologyDrawResult)
		if len(out.AstrologyIDList) != 1 || out.AstrologyIDList[0] != first || out.ExpList[0] <= 0 {
			t.Fatal(out)
		}
		results = append(results, out)
	}
	r = f.load()
	if gameplay.Get(r, 6320) != 10 || gameplay.Get(r, 8320) != 10 || gameplay.Get(r, gameplay.Key(2320, first)) != 2 {
		t.Fatal("draw progress")
	}
	before, _ := json.Marshal(r)
	if f.call("draw", map[string]any{"count": int64(1)}).Response.Code == nil {
		t.Fatal("free exhausted")
	}
	after, _ := json.Marshal(f.load())
	if string(before) != string(after) {
		t.Fatal("refusal mutated")
	}
	f.mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 173902), 2)
		r.Set(gameplay.Key(13005, 173901), 2)
		return nil
	})
	astrologyOK(t, f.call("targetedDraw", map[string]any{"astrologyId": first, "count": int64(2)}))
	if gameplay.Get(f.load(), gameplay.Key(13005, 173902)) != 0 {
		t.Fatal("target cost")
	}
	astrologyOK(t, f.call("levelUpSkill", map[string]any{"astrologyId": first, "skillId": int64(1)}))
	r = f.load()
	if gameplay.Get(r, gameplay.Key(4320, first*10000+1)) != 1 {
		t.Fatal("skill not upgraded")
	}
	f.store.Close()
	var err error
	f.store, err = storage.New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	f.setup()
	entry = astrologyOK(t, f.call("enter", nil)).(map[string]any)
	if len(entry["newlyUnlockedIdList"].([]int64)) != 0 || gameplay.Get(f.load(), 6320) != 12 {
		t.Fatal("reopen")
	}
	f.now = f.now.Add(24 * time.Hour)
	astrologyOK(t, f.call("enter", nil))
	if gameplay.Get(f.load(), 8320) != 0 || gameplay.Get(f.load(), 7320) != 0 || gameplay.Get(f.load(), 6320) != 12 {
		t.Fatal("daily reset")
	}
	if out := os.Getenv("ASTROLOGY_RESULT_OUT"); out != "" {
		buf, _ := json.Marshal(map[string]any{"draws": results, "entry": entry})
		if err = os.WriteFile(out, buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func TestAstrologyConcurrentDebitAndRollback(t *testing.T) {
	f := newAstrologyFixture(t)
	astrologyOK(t, f.call("enter", nil))
	first := f.e.Config.Constants.N("ASTROLOGY_FIRST")
	f.mutate(func(r *storage.Role) error { r.Set(8320, 10); r.Set(gameplay.Key(13005, 173901), 1); return nil })
	var wg sync.WaitGroup
	wins := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := f.reg.Dispatch(f.s, proto.Request{Sequence: 1, Module: "astrology", Operation: "draw", Data: map[string]any{"count": int64(1)}})
			wins <- err == nil && out.Response.Code == nil
		}()
	}
	wg.Wait()
	close(wins)
	n := 0
	for won := range wins {
		if won {
			n++
		}
	}
	if n != 1 || gameplay.Get(f.load(), 6320) != 1 || gameplay.Get(f.load(), gameplay.Key(13005, 173901)) != 0 {
		t.Fatal("concurrent debit", n)
	}
	f.mutate(func(r *storage.Role) error {
		r.Set(6320, 10)
		r.Set(gameplay.Key(13005, 173902), 2)
		r.Set(gameplay.Key(16320, first), f.e.Config.Get("Astrology", first).N("max_exp")-1)
		return nil
	})
	before, _ := json.Marshal(f.load())
	if f.call("targetedDraw", map[string]any{"astrologyId": first, "count": int64(2)}).Response.Code == nil {
		t.Fatal("overfull batch")
	}
	after, _ := json.Marshal(f.load())
	if string(before) != string(after) {
		t.Fatal("partial draw did not roll back")
	}
}
func TestAstrologyEchoAndMultiInheritance(t *testing.T) {
	f := newAstrologyFixture(t)
	astrologyOK(t, f.call("enter", nil))
	id := f.e.Config.Constants.N("ASTROLOGY_FIRST")
	members := f.e.Config.Get("Astrology", id).A("giant")
	f.mutate(func(r *storage.Role) error {
		for _, v := range members {
			g := gameconfig.Number(v)
			r.Set(gameplay.Key(1022, g), 1)
			r.Set(gameplay.Key(2022, g), 5)
			r.Set(gameplay.Key(8022, g), 1)
		}
		r.Set(gameplay.Key(3320, id), 100000)
		return f.e.Sync(r)
	})
	first := gameconfig.Number(members[0])
	before := gameplay.Get(f.load(), gameplay.Key(4099, first))
	astrologyOK(t, f.call("levelUpSkill", map[string]any{"astrologyId": id, "skillId": int64(1)}))
	r := f.load()
	after := gameplay.Get(r, gameplay.Key(4099, first))
	if after <= before {
		t.Fatal("echo not consumed by combat", before, after)
	}
	// Controlled prerequisite stars/experience; upgrade is real and inheritance is compared with its source-excluding baseline.
	f.mutate(func(r *storage.Role) error {
		for _, v := range members {
			r.Set(gameplay.Key(8022, gameconfig.Number(v)), 10)
		}
		return f.e.Sync(r)
	})
	base := f.load()
	a, h := int64(0), int64(0)
	for _, v := range members {
		g := gameconfig.Number(v)
		a += gameplay.Get(base, gameplay.Key(4099, g))
		h += gameplay.Get(base, gameplay.Key(5099, g))
	}
	astrologyOK(t, f.call("levelUpSkill", map[string]any{"astrologyId": id, "skillId": int64(2)}))
	r = f.load()
	rate, err := f.e.SkillValue(292001, 1)
	if err != nil {
		t.Fatal(err)
	}
	den := f.e.Config.Constants.N("ASTROLOGY_RESONANCE_RATE_DENOMINATOR") * int64(len(members))
	for _, v := range members {
		g := gameconfig.Number(v)
		wantA := gameplay.Get(base, gameplay.Key(4099, g)) + int64(math.Ceil(float64(a)*float64(rate)/float64(den)))
		wantH := gameplay.Get(base, gameplay.Key(5099, g)) + int64(math.Ceil(float64(h)*float64(rate)/float64(den)))
		if gameplay.Get(r, gameplay.Key(4099, g)) != wantA || gameplay.Get(r, gameplay.Key(5099, g)) != wantH {
			t.Fatal(fmt.Sprint("inherit mismatch ", g))
		}
	}
	copyBefore, _ := json.Marshal(r)
	f.mutate(func(r *storage.Role) error { return f.e.Sync(r) })
	copyAfter, _ := json.Marshal(f.load())
	if string(copyBefore) != string(copyAfter) {
		t.Fatal("sync duplicated inheritance")
	}
}
