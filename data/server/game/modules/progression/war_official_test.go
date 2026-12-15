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

func TestWarOfficialRealCenterAuthorityConcurrentWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("war-official-ws-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	opened := map[string]int64{}
	for i := 0; i < 12; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
		opened[acc] = now.Unix() - int64(i)*2*86400
	}
	roles, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}, 2: {ID: 2, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
		for i, acc := range members {
			r := rs[acc]
			u.Guilds[int64(i%2+1)].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: now.Unix(), Job: 4}
			r.Set(1052, int64(i%2+1))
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
	var center int64
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[members[0]]
		center = cfg.Get("WarMap", gameplay.Get(r, 71041)).N("center_city")
		// Persistent territory boundary fixture; no live unlock and no claimed native center siege.
		worldData := gameplay.WarTerritory{Cities: map[int64]*gameplay.WarCityBattle{center: {City: center, Round: gameplay.Get(r, 63041), NPC: map[int64]int64{}}}}
		raw, _ := json.Marshal(worldData)
		rs[world].Data["war:territory"] = raw
		return e.WarRecordCityOwnership(rs[world], center, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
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
	good("revoke", members[0], "appointJob", map[string]any{"job": 2})
	revoked, er := c.LoadOrCreate(members[3], makers[members[3]])
	if er != nil {
		t.Fatal(er)
	}
	var count int
	if er = e.WarOfficialEffects(revoked, func(a, b, c int64) error { count++; return nil }); er != nil || count != 0 {
		t.Fatal("revoked effects remain", er, count)
	}
	if call(ra, members[2], "war", "appointJob", map[string]any{"job": 2, "roleId": target}).Response.Code == nil {
		t.Fatal("nonking appointed")
	}
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarRecordCityOwnership(rs[world], center, 2) })
	if er != nil {
		t.Fatal(er)
	}
	changed := good("newKing", members[1], "getOfficialList", nil)
	if len(changed.Response.Data.(map[string]any)["jobList"].([]any)) != 1 {
		t.Fatal("ownership change retained old officials")
	}
	if call(ra, members[0], "war", "appointJob", map[string]any{"job": 2, "roleId": target}).Response.Code == nil {
		t.Fatal("old king authorized after ownership change")
	}
	good("afterRefusal", members[1], "getOfficialList", nil)
	good("secondOwnerAppoint", members[1], "appointJob", map[string]any{"job": 2, "roleId": target})
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		rs[members[3]].Set(gameplay.Key(2004, 116), true)
		_, x := e.UnionCommand(rs[world], rs, rs[members[3]], "leave", map[string]any{})
		return x
	})
	if er != nil {
		t.Fatal(er)
	}
	left, er := c.LoadOrCreate(members[3], makers[members[3]])
	if er != nil {
		t.Fatal(er)
	}
	if gameplay.Get(left, 1042) != 0 {
		t.Fatal("departed official title remains")
	}
	count = 0
	if er = e.WarOfficialEffects(left, func(a, b, c int64) error { count++; return nil }); er != nil || count != 0 {
		t.Fatal("departed official effect remains")
	}
	good("afterLeave", members[1], "getOfficialList", nil)
	now = now.Add(7 * 24 * time.Hour)
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for acc, r := range rs {
			if acc != world {
				if x := e.WarFoundationSync(r); x != nil {
					return x
				}
				if gameplay.Get(r, 1042) != 0 {
					return errors.New("expired official title remains")
				}
			}
		}
		return e.WarOfficialSync(rs[world], rs[members[1]], rs)
	})
	if er != nil {
		t.Fatal(er)
	}
	if output := os.Getenv("WAR_OFFICIAL_FIXTURE_OUT"); output != "" {
		raw, _ := json.MarshalIndent(wires, "", "  ")
		if er = os.WriteFile(output, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
