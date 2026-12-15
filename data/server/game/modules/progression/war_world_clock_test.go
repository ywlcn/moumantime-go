package progression

import (
	"bytes"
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

func TestWarWorldClockRegisteredMixedAccounts(t *testing.T) {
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
	prefix := fmt.Sprintf("war-clock-%d", time.Now().UnixNano())
	world := prefix + "-world"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
	members := []string{}
	opened := map[string]int64{}
	for i := 0; i < 5; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return user.Initial(acc) }
		opened[acc] = now.Unix() - int64(i)*2*86400
	}
	roles, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range members {
			r := rs[acc]
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Joined: now.Unix()}
			r.Set(1052, 1)
			r.Set(3061, opened[acc])
			r.Set(gameplay.Key(2004, 5006), true)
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
		return reg
	}
	ra, rb := mk(a), mk(b)
	call := func(reg *message.Registry, acc string) {
		out, er := reg.Dispatch(&message.Session{Account: acc, RoleID: roles[acc].ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "war", Operation: "enter"})
		if er != nil || out.Response.Code != nil {
			t.Errorf("enter: %v %+v", er, out.Response)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			call(reg, members[i%5])
		}(i)
	}
	wg.Wait()
	check := func(round int64) {
		for _, acc := range members {
			r, er := a.LoadOrCreate(acc, makers[acc])
			if er != nil {
				t.Fatal(er)
			}
			var c gameplay.WarWorldClock
			if er = json.Unmarshal(r.Data["war:world-clock"], &c); er != nil {
				t.Fatal(er)
			}
			if gameplay.Get(r, 3061) != opened[acc] || gameplay.Get(r, 63041) != round || gameplay.Get(r, 71041) != 2 || c.Opened != opened[members[4]] || c.World != world {
				t.Fatalf("mismatch %s round=%d clock=%+v", acc, gameplay.Get(r, 63041), c)
			}
		}
	}
	check(2)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		opened[members[0]] = now.Unix() - 100*86400
		rs[members[0]].Set(3061, opened[members[0]])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call(rb, members[0])
	check(2)
	// A real ownership ledger feeds all five income accounts before they go idle.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v := gameplay.WarTerritory{Cities: map[int64]*gameplay.WarCityBattle{2061: {City: 2061, Round: 2}}}
		raw, _ := json.Marshal(v)
		rs[world].Data["war:territory"] = raw
		if er := e.WarRecordCityOwnership(rs[world], 2061, 1); er != nil {
			return er
		}
		_, _, er := e.WarTerritoryProject(rs[world], rs[members[0]], rs)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, er := e.WarTerritoryProject(rs[world], rs[members[0]], rs)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	check(3)
	for _, acc := range members {
		r, _ := a.LoadOrCreate(acc, makers[acc])
		var rows map[int64]*gameplay.WarCityProduction
		json.Unmarshal(r.Data["war:city-production"], &rows)
		p := rows[2061]
		if p == nil || p.Active || p.Pending != 259200/60*600 {
			t.Fatalf("lazy member income %s: %+v", acc, p)
		}
	}
	call(ra, members[4])
	call(rb, members[0])
	check(3)
	c := open()
	defer c.Close()
	call(mk(c), members[2])
	check(3)
	reg := ra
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
	server := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer server.Close()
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
	first, second := connect(members[0]), connect(members[4])
	defer first.Close()
	defer second.Close()
	write(first, map[string]any{"": int64(2), "mod": "war", "op": "enter"})
	if v := response(first, 2); v["code"] != nil {
		t.Fatal(v)
	}
	write(second, map[string]any{"": int64(2), "mod": "war", "op": "enter"})
	if v := response(second, 2); v["code"] != nil {
		t.Fatal(v)
	}
	check(3)
	now = now.Add(7 * 24 * time.Hour)
	write(second, map[string]any{"": int64(3), "mod": "war", "op": "ping", "data": map[string]any{"cityList": []int64{2061}}})
	if v := response(second, 3); v["code"] != nil {
		t.Fatal(v)
	}
	write(first, map[string]any{"": int64(3), "mod": "war", "op": "enter"})
	if v := response(first, 3); v["code"] != nil {
		t.Fatal(v)
	}
	check(4)
}

func TestWarWorldClockMigrationPreservesTerritoryRound(t *testing.T) {
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Now: func() time.Time { return now }}
	w, r := user.Initial("clock-migration-world"), user.Initial("clock-migration-role")
	r.Set(3061, now.Unix()-86400)
	v := gameplay.WarTerritory{Cities: map[int64]*gameplay.WarCityBattle{2061: {City: 2061, Round: 5}}, Archive: map[int64]map[int64]*gameplay.WarCityBattle{4: {2061: {City: 2061, Round: 4}}}}
	raw, _ := json.Marshal(v)
	w.Data = map[string]json.RawMessage{"war:territory": raw}
	rs := map[string]*storage.Role{w.Account: w, r.Account: r}
	if err := e.WarWorldClockSync(w, rs); err != nil {
		t.Fatal(err)
	}
	var c gameplay.WarWorldClock
	json.Unmarshal(w.Data["war:world-clock"], &c)
	if 1+(now.Unix()-c.Opened)/(7*86400) != 5 || gameplay.Get(r, 3061) != now.Unix()-86400 {
		t.Fatalf("migration rollback %+v", c)
	}
	r.Set(3061, now.Unix()-200*86400)
	if err := e.WarWorldClockSync(w, rs); err != nil {
		t.Fatal(err)
	}
	var after gameplay.WarWorldClock
	json.Unmarshal(w.Data["war:world-clock"], &after)
	if after != c {
		t.Fatal("durable epoch changed")
	}
}
