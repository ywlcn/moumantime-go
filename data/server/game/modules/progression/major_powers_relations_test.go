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
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func relationsFixture(t *testing.T) *majorFixture {
	f := newMajorFixture(t)
	majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(1, 0)))
	for _, r := range f.actors {
		a := r.Account
		_, err := f.a.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 101000), 1000); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	return f
}
func relationApply(master int64) map[string]any {
	return map[string]any{"master": master, "content": "申请成为你的从属！"}
}
func relationApprove(slave int64) map[string]any {
	return map[string]any{"slave": slave, "agree": slave != 0}
}
func TestMajorRelationsEachEndpoint(t *testing.T) {
	f := relationsFixture(t)
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	d := majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if len(d["data"].(map[string]any)["applyBeSlave"].([]any)) != 1 {
		t.Fatal("application absent")
	}
	majorOK(t, f.call(f.rb, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	d = majorOK(t, f.call(f.reopen(), 0, "load", majorLoad(nil)))
	if len(d["data"].(map[string]any)["slaves"].([]any)) != 1 {
		t.Fatal("follower lost on reopen")
	}
	if f.call(f.ra, 1, "battle", majorBattle(2, 0)).Response.Code == nil {
		t.Fatal("follower occupied seat")
	}
	majorOK(t, f.call(f.rb, 1, "releaseSlave", map[string]any{"slave": nil}))
	r, err := f.a.LoadOrCreate(f.actors[1].Account, func() *storage.Role { return user.Initial(f.actors[1].Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 101000)) != 800 || gameplay.Get(r, 2158) != 0 {
		t.Fatal("fee or master wrong")
	}
	if f.call(f.rb, 1, "releaseSlave", map[string]any{"slave": nil}).Response.Code == nil {
		t.Fatal("repeated release accepted")
	}
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.rb, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	majorOK(t, f.call(f.rb, 1, "releaseSlave", map[string]any{"slave": nil}))
	if f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)).Response.Code == nil {
		t.Fatal("second release cooldown missing")
	}
	majorOK(t, f.call(f.ra, 0, "onlySameUnion", nil))
	if f.call(f.rb, 2, "applyBeSlave", relationApply(f.actors[0].ID)).Response.Code == nil {
		t.Fatal("only union let guildless through")
	}
	majorOK(t, f.call(f.ra, 0, "onlySameUnion", nil))
	majorOK(t, f.call(f.rb, 2, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(0)))
	d = majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if len(d["data"].(map[string]any)["applyBeSlave"].([]any)) != 0 {
		t.Fatal("reject all retained requests")
	}
}

func TestMajorRelationsRefusalsAndKick(t *testing.T) {
	f := relationsFixture(t)
	for _, x := range []struct {
		i    int
		data any
	}{{0, relationApply(f.actors[0].ID)}, {1, relationApply(f.actors[3].ID)}, {1, map[string]any{"master": f.actors[0].ID, "content": "<bad>"}}} {
		if f.call(f.ra, x.i, "applyBeSlave", x.data).Response.Code == nil {
			t.Fatal("bad apply accepted")
		}
	}
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	if f.call(f.rb, 2, "approvalBeSlave", relationApprove(f.actors[1].ID)).Response.Code == nil {
		t.Fatal("nonowner accepted request")
	}
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	_, err := f.a.Transaction(f.actors[1].Account, func() *storage.Role { return user.Initial(f.actors[1].Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 101000), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.ra, 1, "releaseSlave", map[string]any{"slave": nil}).Response.Code == nil {
		t.Fatal("insufficient fee accepted")
	}
	d := majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if len(d["data"].(map[string]any)["slaves"].([]any)) != 1 {
		t.Fatal("refusal changed relation")
	}
	majorOK(t, f.call(f.ra, 0, "releaseSlave", map[string]any{"slave": f.actors[1].ID}))
	d = majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if len(d["data"].(map[string]any)["slaves"].([]any)) != 0 {
		t.Fatal("master kick failed")
	}
}

func TestMajorRelationsConcurrentAcceptanceAndRollback(t *testing.T) {
	f := relationsFixture(t)
	majorOK(t, f.call(f.rb, 2, "battle", majorBattle(2, 0)))
	for _, i := range []int{0, 2} {
		majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[i].ID)))
	}
	var wg sync.WaitGroup
	out := make(chan message.Result, 2)
	for _, i := range []int{0, 2} {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := f.ra
			if i == 2 {
				reg = f.rb
			}
			out <- f.call(reg, i, "approvalBeSlave", relationApprove(f.actors[1].ID))
		}(i)
	}
	wg.Wait()
	close(out)
	wins := 0
	for r := range out {
		if r.Response.Code == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("%d accepted masters", wins)
	}
	slave, err := f.a.LoadOrCreate(f.actors[1].Account, func() *storage.Role { return user.Initial(f.actors[1].Account) })
	if err != nil {
		t.Fatal(err)
	}
	masterID := gameplay.Get(slave, 2158)
	var master *storage.Role
	for _, r := range f.actors {
		if r.ID == masterID {
			master = r
		}
	}
	if master == nil {
		t.Fatal("no master")
	}
	initW := func() *storage.Role {
		return &storage.Role{ID: 9000000000588, Account: f.world, Attributes: map[string]any{}}
	}
	initU := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: f.world + "/unions", Attributes: map[string]any{}}
	}
	w, _ := f.a.LoadOrCreate(f.world, initW)
	before := string(w.Data[gameplay.MajorPowersWorldKey])
	fee := gameplay.Get(slave, gameplay.Key(13005, 101000))
	inits := map[string]func() *storage.Role{f.world: initW, f.world + "/unions": initU, slave.Account: func() *storage.Role { return user.Initial(slave.Account) }, master.Account: func() *storage.Role { return user.Initial(master.Account) }}
	_, err = f.a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		roles := map[int64]*storage.Role{slave.ID: rs[slave.Account], master.ID: rs[master.Account]}
		_, er := f.e.MajorPowersRelation(rs[f.world], rs[f.world+"/unions"], rs[slave.Account], roles, "releaseSlave", 0, false, "")
		if er != nil {
			return er
		}
		return fmt.Errorf("forced relation rollback")
	})
	if err == nil {
		t.Fatal("rollback not triggered")
	}
	w, _ = f.a.LoadOrCreate(f.world, initW)
	slave, _ = f.a.LoadOrCreate(slave.Account, func() *storage.Role { return user.Initial(slave.Account) })
	if before != string(w.Data[gameplay.MajorPowersWorldKey]) || gameplay.Get(slave, 2158) != masterID || gameplay.Get(slave, gameplay.Key(13005, 101000)) != fee {
		t.Fatal("partial rollback")
	}
	d := majorOK(t, f.call(f.reopen(), 1, "load", majorLoad(masterID)))
	if d["visit"].(map[string]any)["master"] == nil {
		t.Fatal("reopen failed")
	}
}

func TestMajorRelationsCurrentUnionAndCapacity(t *testing.T) {
	f := relationsFixture(t)
	uaccount := f.world + "/unions"
	initU := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: uaccount, Attributes: map[string]any{}}
	}
	for _, i := range []int{0, 1} {
		a := f.actors[i].Account
		_, err := f.a.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error { r.Set(1052, 100); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	writeUnion := func(include bool) {
		_, err := f.a.Transaction(uaccount, initU, func(r *storage.Role) error {
			g := &gameplay.UnionData{ID: 100, Leader: f.actors[0].ID, Members: map[int64]gameplay.UnionMember{f.actors[0].ID: {ID: f.actors[0].ID, Account: f.actors[0].Account}}}
			if include {
				g.Members[f.actors[1].ID] = gameplay.UnionMember{ID: f.actors[1].ID, Account: f.actors[1].Account}
			}
			b, err := json.Marshal(gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{100: g}})
			r.Data = map[string]json.RawMessage{"unions": b}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	writeUnion(true)
	majorOK(t, f.call(f.ra, 0, "onlySameUnion", nil))
	majorOK(t, f.call(f.rb, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	writeUnion(false)
	if f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)).Response.Code == nil {
		t.Fatal("left union accepted")
	}
	writeUnion(true)
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	majorOK(t, f.call(f.ra, 0, "onlySameUnion", nil))
	a := f.actors[3].Account
	_, err := f.a.Transaction(a, func() *storage.Role { return user.Initial(a) }, func(r *storage.Role) error { r.Set(1061, 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{2, 3} {
		majorOK(t, f.call(f.ra, i, "applyBeSlave", relationApply(f.actors[0].ID)))
		majorOK(t, f.call(f.rb, 0, "approvalBeSlave", relationApprove(f.actors[i].ID)))
	}
	extra := f.actors[0].Account + "-extra"
	r, err := f.a.Transaction(extra, func() *storage.Role { return user.Initial(extra) }, func(r *storage.Role) error { r.Set(1061, 1); r.Set(gameplay.Key(2004, 5888), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	f.actors = append(f.actors, r)
	if f.call(f.ra, 4, "applyBeSlave", relationApply(f.actors[0].ID)).Response.Code == nil {
		t.Fatal("fourth follower accepted")
	}
	d := majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if len(d["data"].(map[string]any)["slaves"].([]any)) != 3 {
		t.Fatal("capacity not three")
	}
}

func TestMajorRelationsWebSocketEachEndpoint(t *testing.T) {
	f := relationsFixture(t)
	ctx := &message.Context{Store: f.a, Engine: f.e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerMajorPowersEntryWorld(reg, f.world)
	reg.PollChanges = ctx.PollChanges
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		n, ok := message.Integer(q.Data)
		if !ok || n < 0 || n >= int64(len(f.actors)) {
			return message.Result{}, fmt.Errorf("bad fixture login")
		}
		s.Account = f.actors[n].Account
		s.RoleID = f.actors[n].ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	frames := []any{}
	binary := []string{}
	connect := func() *websocket.Conn {
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	a, b := connect(), connect()
	send := func(ws *websocket.Conn, n int64, op string, data any) {
		module := "majorPowers"
		if op == "login" {
			module = "user"
		}
		buf, err := msgpack.Marshal(map[string]any{"": n, "mod": module, "op": op, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		if err = ws.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			t.Fatal(err)
		}
	}
	read := func(ws *websocket.Conn) map[string]any {
		ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, buf, err := ws.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err = msgpack.Unmarshal(buf, &v); err != nil {
			t.Fatal(err)
		}
		frames = append(frames, v)
		binary = append(binary, base64.StdEncoding.EncodeToString(buf))
		return v
	}
	ping := func(ws *websocket.Conn) {
		if err := ws.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
			t.Fatal(err)
		}
	}
	send(a, 1, "login", int64(0))
	read(a)
	send(b, 2, "login", int64(1))
	read(b)
	send(a, 3, "load", majorLoad(nil))
	read(a)
	send(b, 4, "load", majorLoad(nil))
	read(b)
	send(b, 5, "applyBeSlave", relationApply(f.actors[0].ID))
	if read(b)["code"] != nil {
		t.Fatal("apply refused")
	}
	ping(a)
	read(a)
	if gameplayNumber(read(a)["opCode"]) != 588802001 {
		t.Fatal("application notice absent")
	}
	send(a, 6, "load", majorLoad(nil))
	read(a)
	send(a, 7, "approvalBeSlave", relationApprove(f.actors[1].ID))
	if gameplayNumber(read(a)["opCode"]) != 588802002 {
		t.Fatal("accept push absent")
	}
	r := read(a)
	if gameplayNumber(r[""]) != 7 || r["code"] != nil {
		t.Fatal(r)
	}
	ping(b)
	read(b)
	send(a, 8, "onlySameUnion", nil)
	r = read(a)
	if gameplayNumber(r[""]) != 8 || r["code"] != nil {
		t.Fatal(r)
	}
	send(b, 9, "releaseSlave", map[string]any{"slave": nil})
	r = read(b)
	if gameplayNumber(r[""]) != 9 || r["code"] != nil {
		t.Fatal(r)
	}
	ping(a)
	pong := read(a)
	dt, ok := pong["changed"].([]any)
	if !ok {
		t.Fatal("parent missing state update")
	}
	count := int64(-1)
	for i := 0; i+1 < len(dt); i += 2 {
		if gameplayNumber(dt[i]) == 9158 {
			count = gameplayNumber(dt[i+1])
		}
	}
	if count != 1 {
		t.Fatal("pong must project prior count before native delta", count)
	}
	r = read(a)
	if gameplayNumber(r["opCode"]) != 588802002 {
		t.Fatal("delete push absent")
	}
	send(a, 10, "load", majorLoad(nil))
	read(a)
	send(b, 11, "releaseSlave", map[string]any{"slave": nil})
	if read(b)["code"] == nil {
		t.Fatal("duplicate charged")
	}
	send(b, 12, "load", majorLoad(nil))
	r = read(b)
	if gameplayNumber(r[""]) != 12 {
		t.Fatal("refusal closed connection")
	}
	if file := os.Getenv("MAJOR_RELATIONS_WIRE_OUT"); file != "" {
		buf, _ := json.MarshalIndent(frames, "", "  ")
		if err := os.WriteFile(file, buf, 0600); err != nil {
			t.Fatal(err)
		}
		buf, _ = json.Marshal(binary)
		if err := os.WriteFile(file+".binary.json", buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
