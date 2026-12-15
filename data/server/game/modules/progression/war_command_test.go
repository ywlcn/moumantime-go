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

func TestWarCommandRealGuildConcurrentWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("war-command-ws-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	opened := map[string]int64{}
	for i := 0; i < 10; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
		opened[acc] = now.Unix() - int64(i)*2*86400
	}
	roles, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}, 2: {ID: 2, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range members {
			r := rs[acc]
			u.Guilds[int64(1)].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: now.Unix(), Job: 4}
			r.Set(1052, int64(1))
			r.Set(gameplay.Key(2021, 1), 101)
			r.Set(gameplay.Key(90041, 1), int64(1000))
			r.Set(gameplay.Key(13005, 101040), 100)
			r.Set(3061, opened[acc])
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		g := u.Guilds[1]
		g.Leader = rs[members[0]].ID
		lead := g.Members[g.Leader]
		lead.Job = 1
		g.Members[g.Leader] = lead
		vice := g.Members[rs[members[1]].ID]
		vice.Job = 6
		g.Members[vice.ID] = vice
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
		m.registerWarCommand(reg, world)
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
	first := good("members", members[0], "getMemInfoList", nil)
	if len(first.Response.Data.(map[string]any)["memInfoList"].([]any)) != 10 {
		t.Fatal("actual member list mismatch")
	}
	appoint := func(id int64, up bool) map[string]any { return map[string]any{"roleId": id, "up": up} }
	if call(ra, members[2], "war", "appointCommander", appoint(roles[members[0]].ID, true)).Response.Code == nil {
		t.Fatal("unauthorized appointment")
	}
	good("appoint", members[0], "appointCommander", appoint(roles[members[0]].ID, true))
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
			v := call(reg, members[0], "war", "appointCommander", appoint(roles[members[1+i%9]].ID, true))
			if v.Response.Code == nil {
				accepted.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if accepted.Load() < 2 {
		t.Fatal("no concurrent appointments")
	}
	w, er := a.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	u, er := gameplay.ReadUnions(w)
	if er != nil {
		t.Fatal(er)
	}
	if len(u.Guilds[1].WarCommand.Commanders) != int(cfg.Constants.N("WAR_COMMANDER_LIMIT")) {
		t.Fatal("commander cap not enforced")
	}
	city := gameplay.Get(roles[members[0]], 21041)
	r, er := a.LoadOrCreate(members[0], makers[members[0]])
	if er != nil {
		t.Fatal(er)
	}
	city = gameplay.Get(r, 21041)
	target := func(id int64, up bool) map[string]any {
		x := map[string]any{"cityTid": id, "up": up}
		if up {
			x["text"] = "集合守城"
		}
		return x
	}
	good("marker", members[0], "setTargetCity", target(city, true))
	for _, badArgs := range []any{map[string]any{"cityTid": city, "up": true, "text": strings.Repeat("长", 21)}, map[string]any{"cityTid": city, "up": 1, "text": "集合"}, map[string]any{"cityTid": city, "up": true}, map[string]any{"cityTid": city, "up": true, "text": "[无效]"}} {
		if call(ra, members[0], "war", "setTargetCity", badArgs).Response.Code == nil {
			t.Fatal("invalid target input accepted")
		}
	}
	filled := int64(1)
	for _, row := range cfg.Tables["WarCity"] {
		if row.N("map") != gameplay.Get(r, 71041) || row.N("tid") == city {
			continue
		}
		v := call(ra, members[0], "war", "setTargetCity", target(row.N("tid"), true))
		if filled < cfg.Constants.N("WAR_TARGET_LIMIT") {
			if v.Response.Code != nil {
				t.Fatal(v.Response.Code)
			}
			filled++
		} else {
			if v.Response.Code == nil {
				t.Fatal("target cap exceeded")
			}
			break
		}
	}
	good("peer", members[9], "getMemInfoList", nil)
	before, er := a.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	snapshot := string(before.Data["unions"])
	rollback := errors.New("forced command rollback")
	if _, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, x := e.WarCommandCommand(rs[world], rs[members[0]], rs, "setTargetCity", gameconfig.Row{"cityTid": city, "up": false})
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
	if string(after.Data["unions"]) != snapshot {
		t.Fatal("rollback leaked marker removal")
	}
	c := open()
	defer c.Close()
	rr, er := c.LoadOrCreate(members[9], makers[members[9]])
	if er != nil {
		t.Fatal(er)
	}
	if rr.Attributes[fmt.Sprint(gameplay.Key(15041, city))] != "集合守城" {
		t.Fatal("peer marker lost on reopen")
	}
	save("reopen", func() []any { x, _ := rr.Snapshot(); return x }())
	good("remove", members[0], "setTargetCity", target(city, false))
	good("revoke", members[1], "appointCommander", appoint(roles[members[0]].ID, false))
	if call(ra, members[0], "war", "setTargetCity", target(city, true)).Response.Code == nil {
		t.Fatal("revoked commander still authorizes marking")
	}
	good("afterRefusal", members[0], "getMemInfoList", nil)
	// A real union departure through the business engine must clear and prune authority.
	good("beforeLeave", members[1], "appointCommander", appoint(roles[members[9]].ID, true))
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		rs[members[9]].Set(gameplay.Key(2004, 116), true)
		_, x := e.UnionCommand(rs[world], rs, rs[members[9]], "leave", map[string]any{})
		return x
	})
	if er != nil {
		t.Fatal(er)
	}
	left, er := b.LoadOrCreate(members[9], makers[members[9]])
	if er != nil {
		t.Fatal(er)
	}
	if gameplay.Get(left, gameplay.Key(19041, left.ID)) != 0 || gameplay.Get(left, 1052) != 0 {
		t.Fatal("departure retained commander authority")
	}
	sharedAfter, er := b.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	unionAfter, er := gameplay.ReadUnions(sharedAfter)
	if er != nil {
		t.Fatal(er)
	}
	if unionAfter.Guilds[1].WarCommand.Commanders[left.ID] {
		t.Fatal("departed commander persisted")
	}
	if output := os.Getenv("WAR_COMMAND_FIXTURE_OUT"); output != "" {
		raw, _ := json.MarshalIndent(wires, "", "  ")
		if er = os.WriteFile(output, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
