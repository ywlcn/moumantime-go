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
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMajorDecreeWebSocketsAndWire(t *testing.T) {
	f := decreeFixture(t)
	reg := f.ra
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
	a, b, c := connect(), connect(), connect()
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
	send := func(ws *websocket.Conn, seq int64, module, op string, data any) map[string]any {
		buf, err := msgpack.Marshal(map[string]any{"": seq, "mod": module, "op": op, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		if err = ws.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 10; i++ {
			v := read(ws)
			if gameconfig.Number(v[""]) == seq {
				return v
			}
		}
		t.Fatal("response missing")
		return nil
	}
	for i, ws := range []*websocket.Conn{a, b, c} {
		send(ws, int64(i+1), "user", "login", int64(i))
	}
	for i, ws := range []*websocket.Conn{a, b, c} {
		r := send(ws, int64(i+4), "majorPowers", "load", majorLoad(nil))
		if r["code"] != nil {
			t.Fatal(r)
		}
	}
	if r := send(a, 7, "majorPowers", "publishDecree", nil); r["code"] != nil {
		t.Fatal(r)
	}
	loaded := majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))["decrees"].([]any)
	id := gameconfig.Number(loaded[0].(map[string]any)["index"])
	if err := b.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
		t.Fatal(err)
	}
	read(b)
	if r := read(b); gameplayNumber(r["opCode"]) != 588802004 {
		t.Fatal("missing decree creation push", r)
	}
	if r := send(b, 8, "majorPowers", "getDecreeDetail", decreeArg(id)); r["code"] != nil {
		t.Fatal(r)
	}
	if r := send(b, 9, "majorPowers", "joinDecree", decreeArg(id)); r["code"] != nil {
		t.Fatal(r)
	}
	send(b, 10, "majorPowers", "getDecreeDetail", decreeArg(id))
	send(b, 11, "majorPowers", "getDecreeJoinerList", map[string]any{"index": id, "page": int64(1), "size": int64(60)})
	f.now = f.now.Add(60 * time.Second)
	if r := send(b, 12, "majorPowers", "claimDecreeReward", decreeArg(id)); r["code"] != nil {
		t.Fatal(r)
	}
	if r := send(b, 13, "majorPowers", "claimDecreeReward", decreeArg(id)); r["code"] == nil {
		t.Fatal("duplicate units paid")
	}
	if r := send(b, 14, "majorPowers", "getDecreeDetail", decreeArg(id)); r["code"] != nil {
		t.Fatal("refusal killed socket", r)
	}
	f.now = f.now.Add(8 * time.Hour)
	if err := b.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
		t.Fatal(err)
	}
	read(b)
	if r := read(b); gameplayNumber(r["opCode"]) != 588802004 || r["data"].(map[string]any)["expired"] != true {
		t.Fatal("missing expire push", r)
	}
	if p := os.Getenv("MAJOR_DECREE_WIRE_OUT"); p != "" {
		raw, err := json.MarshalIndent(frames, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
		raw, _ = json.MarshalIndent(binary, "", "  ")
		if err = os.WriteFile(p+".binary.json", raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func decreeFixture(t *testing.T) *majorFixture {
	f := newMajorFixture(t)
	majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(10, 0)))
	f.now = f.now.Add(100 * time.Hour)
	return f
}
func decreePublish(t *testing.T, f *majorFixture) int64 {
	t.Helper()
	majorOK(t, f.call(f.ra, 0, "publishDecree", nil))
	data := majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	list := data["decrees"].([]any)
	if len(list) == 0 {
		t.Fatal("published decree missing")
	}
	return gameconfig.Number(list[len(list)-1].(map[string]any)["index"])
}
func decreeArg(id int64) map[string]any { return map[string]any{"index": id} }
func TestMajorDecreeProgressAndLifecycle(t *testing.T) {
	f := decreeFixture(t)
	id := decreePublish(t, f)
	d := majorOK(t, f.call(f.ra, 0, "getDecreeDetail", decreeArg(id)))
	if d["participant"] != false || d["publisher"] != f.actors[0].ID {
		t.Fatal(d)
	}
	if f.call(f.ra, 0, "publishDecree", nil).Response.Code == nil {
		t.Fatal("repeat progress spend")
	}
	if f.call(f.ra, 1, "claimDecreeReward", decreeArg(id)).Response.Code == nil {
		t.Fatal("nonparticipant claimed")
	}
	majorOK(t, f.call(f.rb, 1, "joinDecree", decreeArg(id)))
	majorOK(t, f.call(f.rb, 1, "joinDecree", decreeArg(id)))
	d = majorOK(t, f.call(f.rb, 1, "getDecreeDetail", decreeArg(id)))
	if d["participant"] != true {
		t.Fatal("ordinary category")
	}
	list := majorOK(t, f.call(f.ra, 0, "getDecreeJoinerList", map[string]any{"index": id, "page": int64(1), "size": int64(60)}))["joiners"].([]any)
	if len(list) != 1 {
		t.Fatal(list)
	}
	if f.call(f.rb, 3, "joinDecree", decreeArg(id)).Response.Code == nil {
		t.Fatal("cross server joined")
	}
	f.now = f.now.Add(31 * time.Second)
	reward := majorOK(t, f.call(f.rb, 1, "claimDecreeReward", decreeArg(id)))
	if gameconfig.Number(reward["unit"]) <= 0 {
		t.Fatal(reward)
	}
	if f.call(f.ra, 1, "claimDecreeReward", decreeArg(id)).Response.Code == nil {
		t.Fatal("same units paid twice")
	}
	got := majorOK(t, f.call(f.reopen(), 1, "getDecreeDetail", decreeArg(id)))
	if got["unit"] != reward["unit"] || got["claimed"] != reward["claimedTs"] {
		t.Fatal("reopen lost progress")
	}
	f.now = f.now.Add(8 * time.Hour)
	if f.call(f.ra, 0, "getDecreeDetail", decreeArg(id)).Response.Code == nil {
		t.Fatal("expired detail exposed")
	}
	if f.call(f.ra, 0, "claimDecreeReward", decreeArg(id)).Response.Code == nil {
		t.Fatal("expired paid")
	}
	d = majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if len(d["decrees"].([]any)) != 0 {
		t.Fatal("expired list retained")
	}
}
func TestMajorDecreeConcurrentClaimAndRollback(t *testing.T) {
	f := decreeFixture(t)
	id := decreePublish(t, f)
	majorOK(t, f.call(f.rb, 1, "joinDecree", decreeArg(id)))
	f.now = f.now.Add(time.Minute)
	var wg sync.WaitGroup
	out := make(chan message.Result, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := f.ra
			if i%2 != 0 {
				reg = f.rb
			}
			out <- f.call(reg, 1, "claimDecreeReward", decreeArg(id))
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
		t.Fatal("claim winners", wins)
	}
	f.now = f.now.Add(time.Minute)
	initW := func() *storage.Role {
		return &storage.Role{ID: 9000000000588, Account: f.world, Attributes: map[string]any{}}
	}
	w, err := f.a.LoadOrCreate(f.world, initW)
	if err != nil {
		t.Fatal(err)
	}
	before := string(w.Data[gameplay.MajorDecreeWorldKey])
	actor, err := f.a.LoadOrCreate(f.actors[1].Account, func() *storage.Role { return user.Initial(f.actors[1].Account) })
	if err != nil {
		t.Fatal(err)
	}
	beforeActor, _ := json.Marshal(actor.Attributes)
	inits := map[string]func() *storage.Role{f.world: initW}
	for _, r := range f.actors[:2] {
		a := r.Account
		inits[a] = func() *storage.Role { return user.Initial(a) }
	}
	_, err = f.a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		roles := map[int64]*storage.Role{}
		for _, r := range f.actors[:2] {
			roles[r.ID] = rs[r.Account]
		}
		_, er := f.e.MajorDecreeAction(rs[f.world], rs[actor.Account], roles, "claimDecreeReward", id, 0, 0)
		if er != nil {
			return er
		}
		return fmt.Errorf("forced decree rollback")
	})
	if err == nil {
		t.Fatal("rollback missing")
	}
	w, _ = f.a.LoadOrCreate(f.world, initW)
	actor, _ = f.a.LoadOrCreate(actor.Account, func() *storage.Role { return user.Initial(actor.Account) })
	afterActor, _ := json.Marshal(actor.Attributes)
	if before != string(w.Data[gameplay.MajorDecreeWorldKey]) || string(beforeActor) != string(afterActor) {
		t.Fatal("partial decree rollback")
	}
	majorOK(t, f.call(f.reopen(), 1, "claimDecreeReward", decreeArg(id)))
}
func TestMajorDecreeRateChangesDoNotBackdate(t *testing.T) {
	f := newMajorFixture(t)
	majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	f.now = f.now.Add(time.Hour)
	d := majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if gameconfig.Number(d["data"].(map[string]any)["decree"]) != 0 {
		t.Fatal("unoccupied accrued")
	}
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(1, 0)))
	f.now = f.now.Add(time.Hour)
	majorOK(t, f.call(f.rb, 1, "battle", majorBattle(1, f.actors[0].ID)))
	d = majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	want := int64(5000) + f.e.Config.Get("MajorPowersSeat", 2).N("add_decree")
	if gameconfig.Number(d["data"].(map[string]any)["decree"]) != want {
		t.Fatal("old rate", d)
	}
	f.now = f.now.Add(time.Hour)
	d = majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
	if gameconfig.Number(d["data"].(map[string]any)["decree"]) != want {
		t.Fatal("lost seat still accrues")
	}
}

func TestMajorDecreeFrozenSlaveAndDailyProjection(t *testing.T) {
	f := relationsFixture(t)
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(10, 0)))
	f.now = f.now.Add(108 * time.Hour) // 23:00, with real elapsed progress.
	majorOK(t, f.call(f.rb, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	id := decreePublish(t, f)
	majorOK(t, f.call(f.rb, 1, "joinDecree", decreeArg(id)))
	majorOK(t, f.call(f.rb, 2, "joinDecree", decreeArg(id)))
	majorOK(t, f.call(f.ra, 0, "releaseSlave", map[string]any{"slave": f.actors[1].ID}))
	d := majorOK(t, f.call(f.rb, 1, "getDecreeDetail", decreeArg(id)))
	if d["participant"] != false {
		t.Fatal("frozen slave category changed after removal")
	}
	f.now = f.now.Add(2 * time.Hour)
	majorOK(t, f.call(f.rb, 2, "load", majorLoad(nil)))
	r, err := f.a.LoadOrCreate(f.actors[2].Account, func() *storage.Role { return user.Initial(f.actors[2].Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 5158) != 0 {
		t.Fatal("daily counter not projected on load")
	}
	slave := majorOK(t, f.call(f.rb, 1, "claimDecreeReward", decreeArg(id)))["awardData"].(*gameplay.Award)
	other := majorOK(t, f.call(f.rb, 2, "claimDecreeReward", decreeArg(id)))["awardData"].(*gameplay.Award)
	if len(slave.Counts) != 1 || len(other.Counts) != 1 || slave.Counts[0] != other.Counts[0]*5 {
		t.Fatal("frozen award rates", slave, other)
	}
	if f.call(f.rb, 1, "claimDecreeReward", decreeArg(id)).Response.Code == nil {
		t.Fatal("maximum units paid twice")
	}
}

func TestMajorDecreePaginationAppendsLateLowID(t *testing.T) {
	f := decreeFixture(t)
	id := decreePublish(t, f)
	// All 61 joins use exactly the same injected clock. IDs of the first
	// 60 are deliberately larger than the late participant's ID.
	for i := 0; i < 60; i++ {
		account := fmt.Sprintf("%s-pagination-%d", f.actors[0].Account, i)
		roleID := f.actors[0].ID + 1000000000000 + int64(i)
		r, err := f.a.Transaction(account, func() *storage.Role { return &storage.Role{ID: roleID, Account: account, Attributes: map[string]any{}} }, func(r *storage.Role) error {
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 5888), true)
			r.Set(7001, fmt.Sprintf("joiner-%d", i))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		f.actors = append(f.actors, r)
		majorOK(t, f.call(f.ra, len(f.actors)-1, "joinDecree", decreeArg(id)))
	}
	query := func(reg *message.Registry, page int64) []any {
		return majorOK(t, f.call(reg, 0, "getDecreeJoinerList", map[string]any{"index": id, "page": page, "size": int64(60)}))["joiners"].([]any)
	}
	page1 := query(f.ra, 1)
	if len(page1) != 60 {
		t.Fatal("first page not full", len(page1))
	}
	before, _ := json.Marshal(page1)
	majorOK(t, f.call(f.rb, 2, "joinDecree", decreeArg(id)))
	after, _ := json.Marshal(query(f.reopen(), 1))
	if string(before) != string(after) {
		t.Fatal("new low ID reshuffled an already consumed page")
	}
	page2 := query(f.reopen(), 2)
	if len(page2) != 1 || gameconfig.Number(page2[0].(map[string]any)["playerId"]) != f.actors[2].ID {
		t.Fatal("late low ID missing from appended page", page2)
	}
	seen := map[int64]bool{}
	for _, raw := range append(page1, page2...) {
		pid := gameconfig.Number(raw.(map[string]any)["playerId"])
		if seen[pid] {
			t.Fatal("duplicate", pid)
		}
		seen[pid] = true
	}
	if len(seen) != 61 {
		t.Fatal("pagination lost participant")
	}
}
