package progression

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"shiguang/game/message"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	. "shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func helperFixtureWrite(r *storage.Role, k string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if r.Data == nil {
		r.Data = map[string]json.RawMessage{}
	}
	r.Data[k] = b
	return nil
}
func helperFixtureRead(r *storage.Role) (WarPublicWorld, error) {
	var w WarPublicWorld
	e := json.Unmarshal(r.Data["war:public-collect:v1"], &w)
	return w, e
}
func TestMajorHelperActualProducerWebSocketClaim(t *testing.T) {

	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC).Unix())
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(clock.Load(), 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := ""; p != "" {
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
	_ = a
	b := a
	if false {
		b = open()
		defer b.Close()
	}
	prefix := fmt.Sprintf("major-helper-%d", time.Now().UnixNano())
	public, major := prefix+"-public", prefix+"-major"
	members := []string{}
	makers := map[string]func() *storage.Role{}
	seedID := time.Now().UnixNano() % 1000000000000
	serverID := seedID%1000000000 + 1
	for i := int64(0); i < max(int64(10), cfg.Constants.N("WAR_UNION_MEM")*2); i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return &storage.Role{ID: seedID + i, Account: acc, Attributes: map[string]any{}} }
	}
	for i, acc := range []string{public, major} {
		makers[acc] = func() *storage.Role {
			return &storage.Role{ID: seedID + 1000 + int64(i), Account: acc, Attributes: map[string]any{}}
		}
	}
	master, victim, enemy := members[0], members[2], members[1]
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(s *storage.Store, fn func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, fn)
		return er
	}
	var node, city, resource, total int64
	path := []any{}
	must(run(a, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Name: "helper guild", Level: cfg.Constants.N("WAR_UNION_LV"), Members: map[int64]UnionMember{}}, 2: {ID: 2, Name: "enemy guild", Level: cfg.Constants.N("WAR_UNION_LV"), Members: map[int64]UnionMember{}}}}
		byID := map[int64]*storage.Role{}
		for i, acc := range members {
			r := rs[acc]
			byID[r.ID] = r
			gid := int64(i%2 + 1)
			u.Guilds[gid].Members[r.ID] = UnionMember{ID: r.ID, Account: acc, Joined: e.Sec()}
			r.Set(5001, 1)
			r.Set(1052, gid)
			r.Set(1061, serverID)
			r.Set(3061, e.Sec()-8*86400)
			for _, id := range []int64{5006, 2013, 5888} {
				r.Set(Key(2004, id), 1)
			}
			r.Set(Key(2021, 1), 101)
			r.Set(Key(90041, 1), 1000)
			r.Set(24001, 100000)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		rs[master].Set(Key(90041, 1), 50000)
		rs[enemy].Set(Key(90041, 1), 10000)
		if er := helperFixtureWrite(rs[public], "unions", u); er != nil {
			return er
		}
		if _, er := e.MajorPowersEntry(rs[major], rs[master], byID, "load", 0, 0); er != nil {
			return er
		}
		if _, er := e.MajorPowersEntry(rs[major], rs[master], byID, "battle", 1, 0); er != nil {
			return er
		}
		if _, er := e.MajorPowersRelation(rs[major], rs[public], rs[victim], byID, "applyBeSlave", rs[master].ID, false, "真实求助测试"); er != nil {
			return er
		}
		if _, er := e.MajorPowersRelation(rs[major], rs[public], rs[master], byID, "approvalBeSlave", rs[victim].ID, true, ""); er != nil {
			return er
		}
		if er := e.WarPublicCollectSync(rs[public], rs[victim], rs); er != nil {
			return er
		}
		nodes := WarPublicCollectView(rs[public], rs[victim])
		if len(nodes) == 0 {
			return errors.New("no real nodes")
		}
		n := nodes[0]
		node, city, resource, total = n.ID, n.City, n.Resource, n.Total
		home := Get(rs[victim], 21041)
		paths := map[int64][]int64{home: {home}}
		queue := []int64{home}
		for len(queue) > 0 {
			at := queue[0]
			queue = queue[1:]
			if at == city {
				break
			}
			for _, raw := range cfg.Get("WarCity", at).A("near") {
				id := gameconfig.Number(raw)
				if paths[id] == nil {
					paths[id] = append(append([]int64{}, paths[at]...), id)
					queue = append(queue, id)
				}
			}
		}
		for _, id := range paths[city] {
			path = append(path, id)
		}
		if len(path) == 0 {
			return errors.New("unreachable")
		}
		return nil
	}))
	dispatch := func(acc string) error {
		return run(a, func(rs map[string]*storage.Role) error {
			if er := e.WarPublicCollectSync(rs[public], rs[acc], rs); er != nil {
				return er
			}
			_, er := e.WarPublicCollectDispatch(rs[public], rs[acc], rs, gameconfig.Row{"id": node, "cityTid": city, "soldierType": int64(1), "pathList": path})
			return er
		})
	}
	must(dispatch(victim))
	travel := int64(len(path)) * cfg.Constants.N("WAR_ROBBER_MOVE_DURATION")
	clock.Add(travel + 10)
	must(dispatch(enemy))
	clock.Add(travel)
	var args gameconfig.Row
	must(run(a, func(rs map[string]*storage.Role) error {
		if er := e.WarPublicCollectSync(rs[public], rs[enemy], rs); er != nil {
			return er
		}
		w, er := helperFixtureRead(rs[public])
		if er != nil {
			return er
		}
		n := w.Nodes[node]
		if n.BeatID != rs[victim].ID || n.BeatSequence != 1 || n.RoleID != rs[enemy].ID {
			return fmt.Errorf("no actual displacement: %+v", n)
		}
		if _, er = e.MajorHelperBest(rs[major], rs[victim], rs[master]); er != nil {
			return er
		}
		args = gameconfig.Row{"resId": node, "cityTid": city, "enemyId": rs[enemy].ID, "masterId": rs[master].ID}
		return nil
	}))
	_ = resource
	_ = total
	_ = b
	ctx := &message.Context{Store: a, Engine: e, Initialize: func(acc string) *storage.Role {
		if f := makers[acc]; f != nil {
			return f()
		}
		panic("unexpected fixture account")
	}}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerMajorHelperWorld(reg, public, major)
	reg.DrainPushes = ctx.Drain
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		acc := victim
		if q.Data == "master" {
			acc = master
		}
		r, er := a.LoadOrCreate(acc, makers[acc])
		if er != nil {
			return message.Result{}, er
		}
		s.Account = acc
		s.RoleID = r.ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: true}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	conn, _, er := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	must(er)
	defer conn.Close()
	sequence := int64(0)
	helperPushSeen := false
	call := func(mod, op string, data any, want bool) map[string]any {
		t.Helper()
		sequence++
		raw, er := msgpack.Marshal(map[string]any{"": sequence, "mod": mod, "op": op, "data": data})
		must(er)
		must(conn.WriteMessage(websocket.BinaryMessage, raw))
		for n := 0; n < 100; n++ {
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, raw, er = conn.ReadMessage()
			must(er)
			var frame map[string]msgpack.RawMessage
			must(msgpack.Unmarshal(raw, &frame))
			var seq, code int64
			if len(frame[""]) > 0 {
				must(msgpack.Unmarshal(frame[""], &seq))
			}
			if len(frame["opCode"]) > 0 {
				must(msgpack.Unmarshal(frame["opCode"], &code))
			}
			if code == 588882005 {
				helperPushSeen = true
			}
			if seq != sequence {
				continue
			}
			ok := len(frame["code"]) == 0
			if ok != want {
				t.Fatalf("%s success=%v want=%v", op, ok, want)
			}
			var out map[string]any
			if len(frame["data"]) > 0 && string(frame["data"]) != "\xc3" && string(frame["data"]) != "\xc2" && string(frame["data"]) != "\xc0" {
				must(msgpack.Unmarshal(frame["data"], &out))
			}
			return out
		}
		t.Fatal("response missing")
		return nil
	}
	call("user", "login", nil, true)
	best := call("warGrab", "getMasterBestTeam", nil, true)
	if n, _ := message.Integer(best["tid"]); n != 101 {
		t.Fatal(best)
	}
	battle := call("warGrab", "beatCollect", args, true)
	if n, _ := message.Integer(battle["masterId"]); n != args.N("masterId") {
		t.Fatal(battle)
	}
	call("warGrab", "beatCollect", args, false)
	call("user", "login", "master", true)
	award := call("majorPowers", "claimHelperReward", nil, true)
	if award["awardData"] == nil {
		t.Fatal(award)
	}
	call("majorPowers", "claimHelperReward", nil, false)
	if !helperPushSeen {
		t.Fatal("helper record push not delivered")
	}
	call("user", "login", nil, true)
	call("warGrab", "getMasterBestTeam", nil, true)
}
