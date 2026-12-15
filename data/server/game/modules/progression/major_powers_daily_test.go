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

func dailyData(t *testing.T, f *majorFixture, i int) map[string]any {
	t.Helper()
	return majorOK(t, f.call(f.ra, i, "load", majorLoad(nil)))["data"].(map[string]any)
}

func TestMajorDailyWebSocketConsumers(t *testing.T) {
	f := relationsFixture(t)
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	f.now = f.now.Add(24 * time.Hour)
	majorOK(t, f.call(f.ra, 1, "releaseSlave", map[string]any{"slave": nil}))
	ctx := &message.Context{Store: f.a, Engine: f.e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerMajorPowersEntryWorld(reg, f.world)
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		i, ok := message.Integer(q.Data)
		if !ok || i < 0 || i >= int64(len(f.actors)) {
			return message.Result{}, fmt.Errorf("invalid fixture login")
		}
		s.Account = f.actors[i].Account
		s.RoleID = f.actors[i].ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"roleId": s.RoleID}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	frames := []any{}
	binary := []string{}
	send := func(n int64, module, op string, data any) {
		buf, err := msgpack.Marshal(map[string]any{"": n, "mod": module, "op": op, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		if err = ws.WriteMessage(websocket.BinaryMessage, buf); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]any {
		ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, buf, err := ws.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var frame map[string]any
		if err = msgpack.Unmarshal(buf, &frame); err != nil {
			t.Fatal(err)
		}
		frames = append(frames, frame)
		binary = append(binary, base64.StdEncoding.EncodeToString(buf))
		return frame
	}
	send(1, "user", "login", int64(1))
	read()
	send(2, "majorPowers", "load", majorLoad(nil))
	if read()["code"] != nil {
		t.Fatal("load refused")
	}
	send(3, "majorPowers", "claimDailyReward", nil)
	if read()["code"] != nil {
		t.Fatal("claim refused")
	}
	send(4, "majorPowers", "claimDailyReward", nil)
	if read()["code"] == nil {
		t.Fatal("duplicate accepted")
	}
	send(5, "majorPowers", "load", majorLoad(nil))
	if r := read(); r["code"] != nil || gameplayNumber(r[""]) != 5 {
		t.Fatal("refusal broke connection")
	}
	if file := os.Getenv("MAJOR_DAILY_WIRE_OUT"); file != "" {
		buf, _ := json.MarshalIndent(frames, "", "  ")
		if err = os.WriteFile(file, buf, 0600); err != nil {
			t.Fatal(err)
		}
		buf, _ = json.Marshal(binary)
		if err = os.WriteFile(file+".binary.json", buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func dailyWant(t *testing.T, p map[string]any, amount int64, params [3]int64) {
	t.Helper()
	raw, _ := json.Marshal(p["lastParams"])
	var got [3]int64
	_ = json.Unmarshal(raw, &got)
	if p["claimed"] != false || gameconfig.Number(p["lastClaimNum"]) != amount || got != params {
		t.Fatalf("daily snapshot: %v", p)
	}
}
func dailyBalance(t *testing.T, f *majorFixture, i int) int64 {
	t.Helper()
	r, err := f.a.LoadOrCreate(f.actors[i].Account, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return gameplay.Get(r, gameplay.Key(13005, 150001))
}

func TestMajorDailyNativeFieldsHistoryAndReceipts(t *testing.T) {
	f := relationsFixture(t)
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	dailyData(t, f, 2)
	if f.call(f.ra, 0, "claimDailyReward", nil).Response.Code == nil {
		t.Fatal("old history invented")
	}
	f.now = f.now.Add(24 * time.Hour)
	// Mutate before any new-day load: old relation must be settled first.
	majorOK(t, f.call(f.ra, 1, "releaseSlave", map[string]any{"slave": nil}))
	dailyWant(t, dailyData(t, f, 0), 1000, [3]int64{1, 2, 1})
	dailyWant(t, dailyData(t, f, 1), 200, [3]int64{1, 2, 0})
	dailyWant(t, dailyData(t, f, 2), 720, [3]int64{})
	before := dailyBalance(t, f, 1)
	a := majorOK(t, f.call(f.reopen(), 1, "claimDailyReward", map[string]any{}))["awardData"].(*gameplay.Award)
	if len(a.IDs) != 1 || a.IDs[0] != gameplay.Key(13005, 150001) || a.Counts[0] != 200 || dailyBalance(t, f, 1) != before+200 {
		t.Fatal(a)
	}
	if f.call(f.ra, 1, "claimDailyReward", nil).Response.Code == nil {
		t.Fatal("duplicate reward")
	}
	if dailyData(t, f, 1)["claimed"] != true {
		t.Fatal("claim not persisted")
	}
	// Current base rate applies only to the next day, never rewrites old follower amount.
	f.now = f.now.Add(24 * time.Hour)
	dailyWant(t, dailyData(t, f, 1), 720, [3]int64{})
}

func TestMajorDailyCompressedOfflineQueueAndLateEnrollment(t *testing.T) {
	f := relationsFixture(t)
	f.now = f.now.Add(10000 * 24 * time.Hour)
	dailyWant(t, dailyData(t, f, 0), 1000, [3]int64{1, 2, 1})
	w, err := f.a.LoadOrCreate(f.world, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	world, err := gameplay.ReadMajorWorld(w)
	if err != nil {
		t.Fatal(err)
	}
	actor := world.Servers[1].Daily.Actors[f.actors[0].ID]
	if len(actor.Pending) != 1 || actor.Pending[0].To-actor.Pending[0].From != 9999 {
		t.Fatal("offline span not compressed", actor)
	}
	if dailyData(t, f, 2)["claimed"] != true || f.call(f.ra, 2, "claimDailyReward", nil).Response.Code == nil {
		t.Fatal("late registration got past days")
	}
	majorOK(t, f.call(f.ra, 0, "claimDailyReward", nil))
	majorOK(t, f.call(f.ra, 0, "claimDailyReward", nil))
	if dailyBalance(t, f, 0) != 2000 {
		t.Fatal("range not consumed per day")
	}
}

func TestMajorDailyConcurrentClaimAndRollback(t *testing.T) {
	f := relationsFixture(t)
	f.now = f.now.Add(24 * time.Hour)
	dailyData(t, f, 0)
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := f.call(f.ra, 0, "claimDailyReward", nil)
			if r.Response.Code == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if success != 1 || dailyBalance(t, f, 0) != 1000 {
		t.Fatal("concurrent duplicated", success)
	}
	f.now = f.now.Add(24 * time.Hour)
	dailyData(t, f, 0)
	_, err := f.a.TransactionMany(map[string]func() *storage.Role{f.world: func() *storage.Role { return nil }, f.actors[0].Account: func() *storage.Role { return nil }}, func(rs map[string]*storage.Role) error {
		if _, _, err := f.e.MajorDaily(rs[f.world], rs[f.actors[0].Account], true); err != nil {
			return err
		}
		return fmt.Errorf("forced daily rollback")
	})
	if err == nil {
		t.Fatal("no rollback")
	}
	if dailyBalance(t, f, 0) != 1000 {
		t.Fatal("partial grant")
	}
	majorOK(t, f.call(f.reopen(), 0, "claimDailyReward", nil))
	if dailyBalance(t, f, 0) != 2000 {
		t.Fatal("receipt was lost")
	}
}

func TestMajorDailyPushAndRefusals(t *testing.T) {
	f := relationsFixture(t)
	s := &message.Session{Account: f.actors[0].Account, RoleID: f.actors[0].ID, Authenticated: true}
	r, err := f.ra.Dispatch(s, proto.Request{Sequence: 1, Module: "majorPowers", Operation: "load", Data: majorLoad(nil)})
	if err != nil {
		t.Fatal(err)
	}
	majorOK(t, r)
	f.now = f.now.Add(24 * time.Hour)
	pushes, err := f.ra.PollPushes(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(pushes) != 1 || pushes[0].OpCode != 58882007 {
		t.Fatal(pushes)
	}
	pushes, err = f.ra.PollPushes(s)
	if err != nil || len(pushes) != 0 {
		t.Fatal("duplicate daily push", pushes, err)
	}
	if f.call(f.ra, 0, "claimDailyReward", map[string]any{"day": 1}).Response.Code == nil {
		t.Fatal("untrusted day accepted")
	}
	majorOK(t, f.call(f.ra, 0, "claimDailyReward", nil))
	if f.call(f.ra, 3, "claimDailyReward", nil).Response.Code == nil {
		t.Fatal("cross server claim")
	}
	majorOK(t, f.call(f.ra, 0, "load", majorLoad(nil)))
}

func TestMajorDailySeatChangeOverflowAndLegacyMigration(t *testing.T) {
	f := relationsFixture(t)
	f.now = f.now.Add(24 * time.Hour)
	majorOK(t, f.call(f.ra, 0, "battle", majorBattle(2, 0)))
	dailyWant(t, dailyData(t, f, 0), 1000, [3]int64{1, 2, 1})
	// Freeze before mutable configuration changes: old receipt stays exact.
	f.e.Config.Get("MajorPowersSeat", 2)["master_revenue"] = int64(9999)
	dailyWant(t, dailyData(t, f, 0), 1000, [3]int64{1, 2, 1})
	_, err := f.a.Transaction(f.actors[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 150001), int64(9007199254740991)); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.ra, 0, "claimDailyReward", nil).Response.Code == nil {
		t.Fatal("overflow accepted")
	}
	dailyWant(t, dailyData(t, f, 0), 1000, [3]int64{1, 2, 1})
	_, err = f.a.Transaction(f.actors[0].Account, func() *storage.Role { return nil }, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 150001), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	majorOK(t, f.call(f.ra, 0, "claimDailyReward", nil))
	// Simulate a genuine legacy world lacking daily tracking, not a prior receipt.
	f2 := relationsFixture(t)
	_, err = f2.a.Transaction(f2.world, func() *storage.Role { return nil }, func(r *storage.Role) error {
		w, er := gameplay.ReadMajorWorld(r)
		if er != nil {
			return er
		}
		w.Servers[1].Daily = nil
		raw, er := json.Marshal(w)
		r.Data[gameplay.MajorPowersWorldKey] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	f2.now = f2.now.Add(30 * 24 * time.Hour)
	if dailyData(t, f2, 0)["claimed"] != true || f2.call(f2.ra, 0, "claimDailyReward", nil).Response.Code == nil {
		t.Fatal("legacy retroactive reward")
	}
}

func TestMajorDailyIdentityAndNextReceiptPush(t *testing.T) {
	f := relationsFixture(t)
	s := &message.Session{Account: f.actors[0].Account, RoleID: f.actors[0].ID, Authenticated: true}
	load := func() {
		r, err := f.ra.Dispatch(s, proto.Request{Sequence: 1, Module: "majorPowers", Operation: "load", Data: majorLoad(nil)})
		if err != nil {
			t.Fatal(err)
		}
		majorOK(t, r)
	}
	load()
	f.now = f.now.Add(2 * 24 * time.Hour)
	ps, err := f.ra.PollPushes(s)
	if err != nil || len(ps) != 1 {
		t.Fatal(ps, err)
	}
	majorOK(t, f.call(f.ra, 0, "claimDailyReward", nil))
	ps, err = f.ra.PollPushes(s)
	if err != nil || len(ps) != 1 || ps[0].OpCode != 58882007 {
		t.Fatal("next receipt push absent", ps, err)
	}
	_, err = f.a.Transaction(f.world, func() *storage.Role { return nil }, func(r *storage.Role) error {
		w, er := gameplay.ReadMajorWorld(r)
		if er != nil {
			return er
		}
		w.Servers[1].Daily.Actors[f.actors[0].ID].Account = "different-account"
		raw, er := json.Marshal(w)
		r.Data[gameplay.MajorPowersWorldKey] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.ra, 0, "claimDailyReward", nil).Response.Code == nil {
		t.Fatal("identity reuse claimed")
	}
	if dailyBalance(t, f, 0) != 1000 {
		t.Fatal("identity refusal changed inventory")
	}
}

func TestMajorDailyRejectsStaleMasterIdentity(t *testing.T) {
	f := relationsFixture(t)
	majorOK(t, f.call(f.ra, 1, "applyBeSlave", relationApply(f.actors[0].ID)))
	majorOK(t, f.call(f.ra, 0, "approvalBeSlave", relationApprove(f.actors[1].ID)))
	_, err := f.a.Transaction(f.world, func() *storage.Role { return nil }, func(r *storage.Role) error {
		w, er := gameplay.ReadMajorWorld(r)
		if er != nil {
			return er
		}
		rel := w.Servers[1].Relations.Links[f.actors[1].ID]
		rel.MasterAccount = "old-master-account"
		w.Servers[1].Relations.Links[f.actors[1].ID] = rel
		raw, er := json.Marshal(w)
		r.Data[gameplay.MajorPowersWorldKey] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.ra, 1, "load", majorLoad(nil)).Response.Code == nil {
		t.Fatal("stale master identity accepted")
	}
	if f.call(f.ra, 0, "battle", majorBattle(2, 0)).Response.Code == nil {
		t.Fatal("stale follower reassigned to new seat")
	}
	w, err := f.a.LoadOrCreate(f.world, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	world, err := gameplay.ReadMajorWorld(w)
	if err != nil {
		t.Fatal(err)
	}
	if world.Servers[1].Daily.Actors[f.actors[1].ID].Current.Amount != 200 || world.Servers[1].Seats[0].Occupier != f.actors[0].ID {
		t.Fatal("identity refusal leaked state")
	}
}
