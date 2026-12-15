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

func TestWarSituationRealConquestConcurrentWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	prefix := fmt.Sprintf("war-situation-ws-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	opened := map[string]int64{}
	for i := 0; i < 12; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
		opened[acc] = now.Unix() - 12*86400 + 1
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
		m.registerWarSurvey(reg, world)
		m.registerWarSituation(reg, world)
		m.registerWarMovement(reg, world)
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

	assertTip := func(label string, want int64) {
		v := good(label, members[1], "getSituation", nil)
		rows := v.Response.Data.(map[string]any)["tipOffList"].([]any)
		found := false
		for _, x := range rows {
			if gameconfig.Number(x.(map[string]any)["type"]) == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s missing type %d: %v", label, want, rows)
		}
	}
	initial := good("situationBefore", members[1], "getSituation", nil)
	if len(initial.Response.Data.(map[string]any)["tipOffList"].([]any)) != 0 {
		t.Fatal("fabricated situation before actual troops")
	}

	camp := good("cacheBefore", members[0], "getCacheUnionList", map[string]any{"tid": int64(2328)})
	if len(camp.Response.Data.(map[string]any)["unionIdList"].([]any)) != 2 {
		t.Fatal("actual camp guilds missing")
	}
	spy := good("spyBefore", members[1], "getSpyInfo", nil)
	if len(spy.Response.Data.(map[string]any)["infoList"].([]any)) != 1 {
		t.Fatal("spy included self or omitted real other guild")
	}
	if call(ra, members[0], "war", "getCacheUnionList", map[string]any{"tid": int64(1001)}).Response.Code == nil {
		t.Fatal("wrong-map cache accepted")
	}
	// Only mature army and adjacent home are fixtures. No territory/NPC/owner is seeded.
	const center int64 = 2353
	attack := map[string]any{"soldierType": int64(1), "pathList": []any{int64(2328), center}}
	denied := call(ra, members[0], "war", "dispatch", attack)
	if denied.Response.Code == nil {
		t.Fatal("center opened before day five")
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
	assertTip("march", 2)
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

	afterCamp := good("cacheAfter", members[0], "getCacheUnionList", map[string]any{"tid": int64(2328)})
	list := afterCamp.Response.Data.(map[string]any)["unionIdList"].([]any)
	if len(list) != 1 || gameconfig.Number(list[0]) != 2 {
		t.Fatal("captured guild still reported unlanded", list)
	}
	afterSpy := good("spyAfter", members[1], "getSpyInfo", nil).Response.Data.(map[string]any)["infoList"].([]any)
	if len(afterSpy) != 1 || gameconfig.Number(afterSpy[0].(map[string]any)["count"]) != 1 {
		t.Fatal("real territory count missing", afterSpy)
	}
	assertTip("stationed", 3)
	for i := 0; i < 12; i += 2 {
		r, er := b.LoadOrCreate(members[i], makers[members[i]])
		if er != nil {
			t.Fatal(er)
		}
		if gameplay.Get(r, gameplay.Key(89041, 1)) == 6 {
			good(fmt.Sprintf("recall-%d", i), members[i], "recallTeam", map[string]any{"tid": int64(1)})
		}
	}
	assertTip("unguarded", 1)
	var reads atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			v := call(reg, members[1], "war", "getSituation", nil)
			if v.Response.Code == nil {
				rows := v.Response.Data.(map[string]any)["tipOffList"].([]any)
				if len(rows) == 1 && gameconfig.Number(rows[0].(map[string]any)["type"]) == 1 {
					reads.Add(1)
				}
			}
		}(i)
	}
	wg.Wait()
	if reads.Load() != 12 {
		t.Fatal("concurrent survey inconsistent", reads.Load())
	}
	c := open()
	defer c.Close()
	reopenedRole, er := c.LoadOrCreate(members[1], makers[members[1]])
	if er != nil || reopenedRole == nil {
		t.Fatal(er)
	}
	var reopenedInfo any
	_, er = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var readErr error
		reopenedInfo, readErr = e.WarSituationCommand(rs[world], rs[members[1]], rs, "getSituation", gameconfig.Row{})
		return readErr
	})
	if er != nil {
		t.Fatal(er)
	}
	reopenedRows := reopenedInfo.(map[string]any)["tipOffList"].([]any)
	if len(reopenedRows) != 1 || gameconfig.Number(reopenedRows[0].(map[string]any)["type"]) != 1 {
		t.Fatal("fresh Store lost actual territory", reopenedInfo)
	}
	again := call(rb, members[1], "war", "getSituation", nil)
	if again.Response.Code != nil {
		t.Fatal("reopened survey failed", again.Response.Code)
	}
	save("reopen", again.Response)
	out := os.Getenv("WAR_SITUATION_WIRE")
	if out != "" {
		raw, _ := json.MarshalIndent(wires, "", "  ")
		if err := os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
