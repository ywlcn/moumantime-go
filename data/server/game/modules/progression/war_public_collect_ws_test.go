package progression

import (
	"bytes"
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
	"sync/atomic"
	"testing"
	"time"
)

func TestWarPublicCollectWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("war-public-ws-%d", time.Now().UnixNano())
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
		for i, acc := range members {
			r := rs[acc]
			u.Guilds[int64(i%2+1)].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: now.Unix()}
			r.Set(1052, int64(i%2+1))
			r.Set(gameplay.Key(2021, 1), 101)
			r.Set(gameplay.Key(90041, 1), int64(1000+i*9000))
			r.Set(gameplay.Key(13005, 101040), 100)
			r.Set(3061, opened[acc])
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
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
		m.registerWarMass(reg, world)
		m.registerWarPersonal(reg, world)
		m.registerWarPersonalCallback(reg, world)
		m.registerWarLeader(reg, world)
		m.registerWarPublicCollect(reg, world)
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
	account := members[0]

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
	call := func(reg *message.Registry, module, op string, data any) message.Result {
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

	first := call(ra, "war", "enter", nil)
	if first.Response.Code != nil {
		t.Fatal(first.Response.Code)
	}
	save("enter", first.Response)
	nodes := first.Response.Data.(map[string]any)["collectMsgList"].([]any)
	if len(nodes) == 0 {
		t.Fatal("empty node pool")
	}
	n := nodes[0].(map[string]any)
	number := func(x any) int64 { v, _ := message.Integer(x); return v }
	id, city, res, total := number(n["id"]), number(n["cityTid"]), number(n["res"]), number(n["count"])
	initialResource := gameplay.Get(roles[members[0]], gameplay.Key(13005, res)) + gameplay.Get(roles[members[1]], gameplay.Key(13005, res))
	role, _ := a.LoadOrCreate(account, makers[account])
	home := gameplay.Get(role, 21041)
	paths := map[int64][]int64{home: {home}}
	queue := []int64{home}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if at == city {
			break
		}
		for _, v := range cfg.Get("WarCity", at).A("near") {
			next := gameconfig.Number(v)
			if paths[next] == nil {
				paths[next] = append(append([]int64{}, paths[at]...), next)
				queue = append(queue, next)
			}
		}
	}
	path := []any{}
	for _, v := range paths[city] {
		path = append(path, v)
	}
	if len(path) == 0 {
		t.Fatal("unreachable node")
	}
	dispatch := map[string]any{"soldierType": 1, "fightType": 4, "id": id, "cityTid": city, "pathList": path}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			if call(reg, "warGrab", "dispatch", dispatch).Response.Code == nil {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("12 connection unique dispatch", wins.Load())
	}
	travel := time.Duration(len(path)) * time.Duration(cfg.Constants.N("WAR_ROBBER_MOVE_DURATION")) * time.Second
	now = now.Add(travel + 10*time.Second)
	info := call(rb, "warGrab", "getCollectInfo", map[string]any{"id": id})
	if info.Response.Code != nil {
		t.Fatal(info.Response.Code)
	}
	save("occupy", info.Response)
	account = members[1]
	if out := call(rb, "war", "enter", nil); out.Response.Code != nil {
		t.Fatal(out.Response.Code)
	}
	if out := call(rb, "warGrab", "dispatch", dispatch); out.Response.Code != nil {
		t.Fatal("attack", out.Response.Code)
	}
	now = now.Add(travel)
	info = call(ra, "warGrab", "getCollectInfo", map[string]any{"id": id})
	if info.Response.Code != nil {
		t.Fatal(info.Response.Code)
	}
	save("afterBattle", info.Response)
	if number(info.Response.Data.(map[string]any)["occupyTeam"].(map[string]any)["roleId"]) != roles[account].ID {
		t.Fatal("wrong occupier")
	}
	loser, _ := a.LoadOrCreate(members[0], makers[members[0]])
	winRole, _ := a.LoadOrCreate(account, makers[account])
	if gameplay.Get(loser, gameplay.Key(13005, res)) <= 0 || gameplay.Get(loser, gameplay.Key(90041, 1)) != 900 || gameplay.Get(winRole, gameplay.Key(90041, 1)) != 9900 {
		t.Fatal("resource or losses not durable")
	}
	account = members[0]
	settle := call(ra, "warGrab", "eventSettle", map[string]any{"posTidList": []any{}})
	if settle.Response.Code != nil {
		t.Fatal("loser settlement", settle.Response.Code)
	}
	save("loserReceipt", settle.Response)
	account = members[1]
	now = now.Add(10 * time.Second)
	back := call(ra, "warGrab", "callBack", map[string]any{"soldierType": 1, "fightType": 4})
	if back.Response.Code != nil {
		t.Fatal("recall", back.Response.Code)
	}
	settle = call(rb, "warGrab", "eventSettle", map[string]any{"posTidList": []any{}})
	if settle.Response.Code != nil {
		t.Fatal("winner receipt", settle.Response.Code)
	}
	save("winnerReceipt", settle.Response)
	now = now.Add(travel + time.Second)
	last := call(ra, "war", "enter", nil)
	save("final", last.Response)
	if last.Response.Code != nil {
		t.Fatal(last.Response.Code)
	}
	nodes = last.Response.Data.(map[string]any)["collectMsgList"].([]any)
	left := int64(-1)
	for _, raw := range nodes {
		n := raw.(map[string]any)
		if number(n["id"]) == id {
			left = number(n["leftCnt"])
		}
	}
	loser, _ = a.LoadOrCreate(members[0], makers[members[0]])
	winRole, _ = a.LoadOrCreate(account, makers[account])
	if gameplay.Get(loser, gameplay.Key(13005, res))+gameplay.Get(winRole, gameplay.Key(13005, res))-initialResource+left != total {
		t.Fatalf("WS resource conservation resource=%d loser=%d winner=%d left=%d total=%d", res, gameplay.Get(loser, gameplay.Key(13005, res)), gameplay.Get(winRole, gameplay.Key(13005, res)), left, total)
	}
	if finalInfo := call(ra, "warGrab", "getCollectInfo", map[string]any{"id": id}); finalInfo.Response.Code != nil {
		t.Fatal(finalInfo.Response.Code)
	}
	if p := os.Getenv("WAR_PUBLIC_COLLECT_WS_FIXTURE"); p != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
