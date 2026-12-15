package progression

import (
	"bytes"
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
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSixCampCommandWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	prefix := fmt.Sprintf("six-reports-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, a := range []string{account, peer} {
			rs[a].Set(gameplay.Key(2004, 1034), true)
			rs[a].Set(gameplay.Key(2021, 1), 101)
			rs[a].Set(gameplay.Key(55099, 1), 10000)
		}
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Leader: rs[account].ID, Members: map[int64]gameplay.UnionMember{rs[account].ID: {ID: rs[account].ID, Account: account}, rs[peer].ID: {ID: rs[peer].ID, Account: peer}}}}}
		raw, er := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampBase(reg, world)
	m.registerSixCampMilitary(reg, world)
	m.registerSixCampMovement(reg, world)
	m.registerSixCampTiles(reg, world)
	m.registerSixCampBattle(reg, world)
	m.registerSixCampReports(reg, world)
	m.registerSixCampCommand(reg, world)
	reg.PollChanges = ctx.PollChanges
	reg.DrainPushes = ctx.Drain
	reg.BroadcastResult = ctx.BroadcastResult
	// Dedicated test ticket route binds only the two pre-created isolated accounts.
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, _ := message.Object(q.Data)
		account, _ := obj["token"].(string)
		r := roles[account]
		if r == nil || account == world {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid test ticket")}, nil
		}
		s.Account = account
		s.RoleID = r.ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"id": r.ID}}}, nil
	})
	var handlers sync.WaitGroup
	gw := &gateway.Gateway{Registry: reg}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer func() { server.Close(); handlers.Wait() }()
	write := func(c *websocket.Conn, v any) {
		t.Helper()
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err = c.WriteMessage(websocket.BinaryMessage, raw); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c *websocket.Conn) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		d := msgpack.NewDecoder(bytes.NewReader(raw))
		d.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
			n, err := d.DecodeMapLen()
			if err != nil {
				return nil, err
			}
			m := map[string]any{}
			for i := 0; i < n; i++ {
				k, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				v, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				m[fmt.Sprint(k)] = v
			}
			return m, nil
		})
		out := map[string]any{}
		if err = d.Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			n, _ := message.Integer(v[""])
			if n == seq {
				return v
			}
		}
	}
	connect := func(account string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), http.Header{"Origin": []string{server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		write(c, map[string]any{"": int64(1), "mod": "user", "op": "login", "data": map[string]any{"token": account}})
		if v := response(c, 1); v["code"] != nil {
			t.Fatal(v)
		}
		return c
	}
	a, b := connect(account), connect(peer)
	defer a.Close()
	defer b.Close()
	seq := int64(2)
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": "sixCamp", "op": op, "data": data})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatalf("%s: %+v", op, v)
		}
		return v
	}
	entry := map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1}
	call(a, "enter", entry, true)
	call(b, "enter", entry, true)
	appoint := map[string]any{"activityId": 812, "commanderList": []any{roles[peer].ID}}
	call(b, "setCommander", appoint, false)
	call(a, "setCommander", map[string]any{"activityId": 812, "commanderList": []any{roles[peer].ID, roles[peer].ID}}, false)
	call(a, "setCommander", appoint, true)
	heartbeat := func(c *websocket.Conn) map[int64]any {
		write(c, "p")
		for {
			v := read(c)
			if v["t"] != nil {
				out := map[int64]any{}
				if dt, ok := v["changed"].([]any); ok {
					for i := 0; i+1 < len(dt); i += 2 {
						id, valid := message.Integer(dt[i])
						if key, ok := dt[i].(string); ok {
							parsed, err := strconv.ParseInt(key, 10, 64)
							valid = err == nil && strconv.FormatInt(parsed, 10) == key
							id = parsed
						}
						if !valid {
							t.Fatalf("invalid attribute key: %v", dt[i])
						}
						out[id] = dt[i+1]
					}
				}
				return out
			}
		}
	}
	attrs := heartbeat(b)
	appointedAttrs := attrs
	if attrs[gameplay.Key(28147, roles[peer].ID)] != true {
		t.Fatal("peer missing real commander update", attrs)
	}
	mark := func(text string) map[string]any {
		return map[string]any{"activityId": 812, "tileTid": int64(193), "type": int64(1), "text": text, "tileList": []any{int64(195), int64(0), int64(0)}}
	}
	call(b, "setStrategicObj", mark("advance"), true)
	attrs = heartbeat(a)
	if attrs[59147] != "advance" || gameconfig.Number(attrs[61147]) != 193 || gameconfig.Number(attrs[gameplay.Key(29147, 195)]) != 1 {
		t.Fatal("leader missing peer strategy", attrs)
	}
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := e.SixCampCommandApply(rs[world], rs[account], "setStrategicObj", gameconfig.Row(mark("rollback"))); er != nil {
			return er
		}
		return errors.New("abort command")
	})
	if err == nil {
		t.Fatal("rollback missing")
	}
	call(a, "ping", entry, true)
	saved, err := store.LoadOrCreate(account, makers[account])
	if err != nil || saved.Attributes["59147"] != "advance" {
		t.Fatal("command rollback leaked", err)
	}
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(account)
		windows = append(windows, c)
		defer c.Close()
	}
	for i, c := range windows {
		write(c, map[string]any{"": int64(1000 + i), "mod": "sixCamp", "op": "setStrategicObj", "data": mark(fmt.Sprintf("target-%d", i))})
	}
	for i, c := range windows {
		if v := response(c, int64(1000+i)); v["code"] != nil {
			t.Fatal("concurrent commander update failed", v)
		}
	}
	saved, err = store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	last := saved.Attributes["59147"]
	if !strings.HasPrefix(fmt.Sprint(last), "target-") {
		t.Fatal("missing persisted concurrent target")
	}
	attrs = heartbeat(b)
	if attrs[59147] != last {
		t.Fatal("peer observed stale command", attrs[59147], last)
	}
	if configPath := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); configPath != "" {
		other, er := storage.OpenConfig(configPath)
		if er != nil {
			t.Fatal(er)
		}
		errorsOut := make(chan error, 12)
		var writes sync.WaitGroup
		for i := 0; i < 12; i++ {
			writes.Add(1)
			go func(i int) {
				defer writes.Done()
				db := store
				if i%2 == 1 {
					db = other
				}
				_, er := db.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if er := e.SixCampCommandApply(rs[world], rs[account], "setStrategicObj", gameconfig.Row(mark(fmt.Sprintf("dual-store-%d", i)))); er != nil {
						return er
					}
					for _, a := range []string{account, peer} {
						if er := e.SixCampCommandProject(rs[world], rs[a]); er != nil {
							return er
						}
					}
					return nil
				})
				errorsOut <- er
			}(i)
		}
		writes.Wait()
		close(errorsOut)
		other.Close()
		for er := range errorsOut {
			if er != nil {
				t.Fatal(er)
			}
		}
		reopened, er := storage.OpenConfig(configPath)
		if er != nil {
			t.Fatal(er)
		}
		latest, er := reopened.LoadOrCreate(account, makers[account])
		if er != nil {
			reopened.Close()
			t.Fatal(er)
		}
		latestPeer, er := reopened.LoadOrCreate(peer, makers[peer])
		reopened.Close()
		if er != nil || !strings.HasPrefix(fmt.Sprint(latest.Attributes["59147"]), "dual-store-") || latest.Attributes["59147"] != latestPeer.Attributes["59147"] {
			t.Fatal("dual Store concurrent command/reopen diverged", er)
		}
	}
	call(a, "setCommander", map[string]any{"activityId": 812, "commanderList": []any{}}, true)
	call(b, "setStrategicObj", mark("forbidden"), false)
	attrs = heartbeat(b)
	if gameconfig.Number(attrs[gameplay.Key(28147, roles[peer].ID)]) != 0 || attrs[gameplay.Key(28147, roles[peer].ID)] == true {
		t.Fatal("revocation missing")
	}
	call(a, "setStrategicObj", map[string]any{"activityId": 812, "tileTid": 0, "type": 0, "text": "", "tileList": []any{0, 0, 0}}, true)
	b.Close()
	b2 := connect(peer)
	defer b2.Close()
	call(b2, "enter", entry, true)
	cleared, err := store.LoadOrCreate(peer, makers[peer])
	if err != nil || cleared.Attributes["59147"] != "" || gameplay.Get(cleared, 61147) != 0 || gameplay.Get(cleared, gameplay.Key(29147, 195)) != 0 {
		t.Fatal("strategy clear/relogin failed", err)
	}
	call(a, "setCommander", appoint, true)
	_, err = store.Transaction(world, makers[world], func(shared *storage.Role) error {
		u, er := gameplay.ReadUnions(shared)
		if er != nil {
			return er
		}
		delete(u.Guilds[71].Members, roles[peer].ID)
		u.Guilds[72] = &gameplay.UnionData{ID: 72, Leader: roles[peer].ID, Members: map[int64]gameplay.UnionMember{roles[peer].ID: {ID: roles[peer].ID, Account: peer}}}
		raw, er := json.Marshal(u)
		shared.Data["unions"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call(b2, "enter", entry, true)
	call(b2, "setStrategicObj", mark("other union"), true)
	call(a, "ping", entry, true)
	saved, err = store.LoadOrCreate(account, makers[account])
	if err != nil || saved.Attributes["59147"] != "" || gameplay.Get(saved, gameplay.Key(28147, roles[peer].ID)) != 0 {
		t.Fatal("changed union command leaked", err)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_COMMAND_FIXTURE"); p != "" {
		peerRole, er := store.LoadOrCreate(peer, makers[peer])
		if er != nil {
			t.Fatal(er)
		}
		a1, er := saved.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		a2, er := peerRole.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"leader": a1, "peer": a2, "leaderID": roles[account].ID, "peerID": roles[peer].ID, "appointed": appointedAttrs}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
