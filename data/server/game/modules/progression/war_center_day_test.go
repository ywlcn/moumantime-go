package progression

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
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
	"sync/atomic"
	"testing"
	"time"
)

func TestWarCenterDayConcurrentRealWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 15, 59, 59, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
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
	prefix := fmt.Sprintf("war-center-day-ws-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	opened := map[string]int64{}
	for i := 0; i < 12; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
		opened[acc] = now.Unix() - 12*86400 - 12*3600
	}
	roles, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}, 2: {ID: 2, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
		for i, acc := range members {
			r := rs[acc]
			u.Guilds[int64(i%2+1)].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: now.Unix(), Job: 4}
			r.Set(1052, int64(i%2+1))
			r.Set(gameplay.Key(2021, 1), 124)
			r.Set(gameplay.Key(51041, 1), 50)
			r.Set(gameplay.Key(59041, 1), 450)
			r.Set(gameplay.Key(90041, 1), int64(50000))
			r.Set(gameplay.Key(13005, 101040), 100)
			r.Set(3061, opened[acc])
			r.Set(84041, 1)
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
			r.Set(21041, 2328)
			r.Set(25041, 2328)
		}
		g := u.Guilds[1]
		g.Leader = rs[members[0]].ID
		lead := g.Members[g.Leader]
		lead.Job = 1
		g.Members[g.Leader] = lead
		g2 := u.Guilds[2]
		g2.Leader = rs[members[1]].ID
		vice := g2.Members[rs[members[1]].ID]
		vice.Job = 6
		g2.Members[vice.ID] = vice
		raw, _ := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: s, Engine: e, Initialize: user.Initial}}
		m.registerWarOfficial(reg, world)
		m.registerWarMass(reg, world)
		m.registerWarAssault(reg, world)
		reg.DrainPushes = m.Context.Drain
		return reg
	}
	ra, rb := mk(a), mk(b)
	wires := map[string]string{}
	var wireMu sync.Mutex
	save := func(k string, v any) {
		raw, er := msgpack.Marshal(v)
		if er != nil {
			t.Error(er)
			return
		}
		wireMu.Lock()
		wires[k] = base64.StdEncoding.EncodeToString(raw)
		wireMu.Unlock()
	}

	servers := map[*message.Registry]*httptest.Server{}
	var handlersWG sync.WaitGroup
	for _, reg := range []*message.Registry{ra, rb} {
		reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, _ := message.Object(q.Data)
			acc, _ := obj["token"].(string)
			r := roles[acc]
			if r == nil || acc == world {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid test ticket")}, nil
			}
			s.Account = acc
			s.RoleID = r.ID
			s.Authenticated = true
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: true}}, nil
		})
		gw := &gateway.Gateway{Registry: reg}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handlersWG.Add(1)
			defer handlersWG.Done()
			gw.ServeHTTP(w, r)
		}))
		defer srv.Close()
		servers[reg] = srv
	}
	defer handlersWG.Wait()
	call := func(reg *message.Registry, account, module, op string, data any) message.Result {
		srv := servers[reg]
		c, _, er := websocket.DefaultDialer.Dial(strings.Replace(srv.URL, "http", "ws", 1), http.Header{"Origin": []string{srv.URL}})
		if er != nil {
			t.Error(er)
			return message.Result{Response: proto.Refuse(1, "dial")}
		}
		defer c.Close()
		exchange := func(seq int64, module, op string, data any) proto.Response {
			raw, er := msgpack.Marshal(map[string]any{"": seq, "mod": module, "op": op, "data": data})
			if er != nil {
				t.Error(er)
			}
			c.SetWriteDeadline(time.Now().Add(20 * time.Second))
			if er = c.WriteMessage(websocket.BinaryMessage, raw); er != nil {
				t.Error(er)
			}
			var pending *proto.Response
			for {
				c.SetReadDeadline(time.Now().Add(30 * time.Second))
				_, raw, er = c.ReadMessage()
				if er != nil {
					t.Error(er)
					return proto.Refuse(seq, "read")
				}
				d := msgpack.NewDecoder(bytes.NewReader(raw))
				d.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
					n, er := d.DecodeMapLen()
					if er != nil {
						return nil, er
					}
					out := map[string]any{}
					for i := 0; i < n; i++ {
						k, er := d.DecodeInterface()
						if er != nil {
							return nil, er
						}
						v, er := d.DecodeInterface()
						if er != nil {
							return nil, er
						}
						out[fmt.Sprint(k)] = v
					}
					return out, nil
				})
				var fields map[string]any
				if er = d.Decode(&fields); er != nil {
					t.Error(er)
					return proto.Refuse(seq, "decode")
				}
				if fields["t"] != nil && pending != nil {
					return *pending
				}
				if opCode, ok := message.Integer(fields["opCode"]); ok {
					wireMu.Lock()
					raw, _ := msgpack.Marshal(fields)
					wires[fmt.Sprintf("push-%d-%d", opCode, len(wires))] = base64.StdEncoding.EncodeToString(raw)
					wireMu.Unlock()
				}
				received, _ := message.Integer(fields[""])
				if received == seq {
					pending = &proto.Response{Sequence: received, Code: fields["code"], Data: fields["data"]}
					if dt, ok := fields["changed"].([]any); ok {
						pending.Changed = dt
					}
					ping, _ := msgpack.Marshal("p")
					if er = c.WriteMessage(websocket.BinaryMessage, ping); er != nil {
						t.Error(er)
						return proto.Refuse(seq, "heartbeat write")
					}
				}
			}
		}
		if r := exchange(1, "user", "login", map[string]any{"token": account}); r.Code != nil {
			return message.Result{Response: r}
		}
		return message.Result{Response: exchange(2, module, op, data)}
	}

	good := func(label, account, op string, args any) message.Result {
		v := call(ra, account, "war", op, args)
		if v.Response.Code != nil {
			t.Fatalf("%s: %v", op, v.Response.Code)
		}
		save(label, v.Response)
		return v
	}
	empty := good("empty", members[0], "getOfficialList", nil)
	if len(empty.Response.Data.(map[string]any)["jobList"].([]any)) != 0 {
		t.Fatal("invented king without center ownership")
	}
	if call(ra, members[0], "war", "appointJob", map[string]any{"job": 2, "roleId": roles[members[3]].ID}).Response.Code == nil {
		t.Fatal("leader became king without actual center")
	}

	// Only mature army and adjacent home are fixtures. No territory/NPC/owner is seeded.
	const center int64 = 2353
	attack := map[string]any{"soldierType": int64(1), "pathList": []any{int64(2328), center}}
	denied := call(ra, members[0], "war", "dispatch", attack)
	if denied.Response.Code == nil {
		t.Fatal("center allowed on Friday")
	}
	save("closed", denied.Response)
	now = now.Add(time.Second)
	var depart atomic.Int64
	var departWG sync.WaitGroup
	for i := 0; i < 12; i++ {
		departWG.Add(1)
		go func(i int) {
			defer departWG.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			if call(reg, members[0], "war", "dispatch", attack).Response.Code == nil {
				depart.Add(1)
			}
		}(i)
	}
	departWG.Wait()
	if depart.Load() != 1 {
		t.Fatalf("duplicate dispatch %d", depart.Load())
	}
	for i := 2; i < 12; i += 2 {
		good(fmt.Sprintf("depart-%d", i), members[i], "dispatch", attack)
	}
	beforeWorld, er := a.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	var untouched gameplay.WarTerritory
	if er = json.Unmarshal(beforeWorld.Data["war:territory"], &untouched); er != nil {
		t.Fatal(er)
	}
	npcTotal := int64(0)
	for _, v := range untouched.Cities[center].NPC {
		npcTotal += v
	}
	if npcTotal != 320 || untouched.Cities[center].Owner != 0 {
		t.Fatal("not all configured neutral NPCs present", npcTotal)
	}
	now = now.Add(2 * time.Hour)
	aborted := errors.New("rollback actual NPC combat")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if x := e.WarAssaultSettle(rs[world], rs[members[0]], rs); x != nil {
			return x
		}
		return aborted
	})
	if !errors.Is(err, aborted) {
		t.Fatal(err)
	}
	afterWorld, er := b.LoadOrCreate(world, makers[world])
	if er != nil || string(afterWorld.Data["war:territory"]) != string(beforeWorld.Data["war:territory"]) {
		t.Fatal("rollback leaked combat", er)
	}
	for i := 0; i < 4; i++ {
		good(fmt.Sprintf("settle-%d", i), members[0], "ping", map[string]any{"cityList": []any{center}})
	}
	captured, er := b.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	var territory gameplay.WarTerritory
	if er = json.Unmarshal(captured.Data["war:territory"], &territory); er != nil {
		t.Fatal(er)
	}
	actual := territory.Cities[center]
	remaining := int64(0)
	kills := int64(0)
	for _, n := range actual.NPC {
		remaining += n
	}
	for _, n := range actual.Contributions[1] {
		kills += n
	}
	if actual.Owner != 1 || actual.FirstOwner != 1 || remaining != 0 || kills != 320 {
		t.Fatalf("natural conquest incomplete owner=%d remaining=%d kills=%d", actual.Owner, remaining, kills)
	}
	survivors := int64(0)
	for i := 0; i < 12; i += 2 {
		r, x := b.LoadOrCreate(members[i], makers[members[i]])
		if x != nil {
			t.Fatal(x)
		}
		survivors += gameplay.Get(r, gameplay.Key(90041, 1))
	}
	if survivors >= 300000 || survivors <= 0 {
		t.Fatal("actual losses missing", survivors)
	}
	t.Logf("natural conquest center=%d configured NPC=%d actual kills=%d surviving soldiers=%d", center, npcTotal, kills, survivors)
	current, x := b.LoadOrCreate(members[0], makers[members[0]])
	if x != nil {
		t.Fatal(x)
	}
	snapshot, _ := current.Snapshot()
	save("openingSnapshot", snapshot)
	save("openingNow", now.Unix())
	king := good("king", members[0], "getOfficialList", nil)
	jobs := king.Response.Data.(map[string]any)["jobList"].([]any)
	if len(jobs) != 1 {
		t.Fatal("king missing")
	}
	good("unions", members[0], "getJoinUnionInfo", nil)
	search := good("search", members[0], "getJobAppointList", map[string]any{"findUnionId": 2, "findText": fmt.Sprint(roles[members[3]].ID)})
	if len(search.Response.Data.(map[string]any)["roleList"].([]any)) != 1 {
		t.Fatal("real role filter failed")
	}
	target := roles[members[3]].ID
	good("appoint", members[0], "appointJob", map[string]any{"job": 2, "roleId": target})
	peer := good("peer", members[3], "getOfficialList", nil)
	if len(peer.Response.Data.(map[string]any)["jobList"].([]any)) != 2 {
		t.Fatal("peer official missing")
	}
	before, er := a.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	snap := string(before.Data["war:official:v1"])
	rollback := errors.New("forced official rollback")
	if _, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, x := e.WarOfficialCommand(rs[world], rs[members[0]], rs, "appointJob", gameconfig.Row{"job": int64(3), "roleId": target})
		if x != nil {
			return x
		}
		return rollback
	}); !errors.Is(er, rollback) {
		t.Fatal(er)
	}
	after, er := b.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	if string(after.Data["war:official:v1"]) != snap {
		t.Fatal("rollback leaked official movement")
	}
	var wg sync.WaitGroup
	var accepted atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			v := call(reg, members[0], "war", "appointJob", map[string]any{"job": 2 + i%8, "roleId": target})
			if v.Response.Code == nil {
				accepted.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if accepted.Load() != 12 {
		t.Fatal("legal concurrent appointments failed", accepted.Load())
	}
	final := good("final", members[3], "getOfficialList", nil)
	n := 0
	for _, raw := range final.Response.Data.(map[string]any)["jobList"].([]any) {
		x := raw.(map[string]any)
		id, _ := message.Integer(x["roleId"])
		if id == target {
			n++
		}
	}
	if n != 1 {
		t.Fatal("same role got multiple offices")
	}
	good("assignEffect", members[0], "appointJob", map[string]any{"job": 2, "roleId": target})
	c := open()
	defer c.Close()
	rr, er := c.LoadOrCreate(members[3], makers[members[3]])
	if er != nil {
		t.Fatal(er)
	}
	effects := map[string]int64{}
	if er = e.WarOfficialEffects(rr, func(effect, arg, val int64) error { effects[fmt.Sprintf("%d:%d", effect, arg)] += val; return nil }); er != nil {
		t.Fatal(er)
	}
	if effects["3005:2"] != 50 || effects["1013:1"] != 100 {
		t.Fatal("actual official skill effects missing", effects)
	}
	save("reopen", func() []any { x, _ := rr.Snapshot(); return x }())

	out := os.Getenv("WAR_CENTER_DAY_WIRE")
	if out != "" {
		raw, _ := json.MarshalIndent(wires, "", "  ")
		if err := os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
