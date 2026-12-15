package progression

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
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

func rosterMap(t *testing.T, r message.Result) map[string]any {
	t.Helper()
	okMobei(t, r)
	return r.Response.Data.(map[string]any)
}
func rosterUnionEdit(t *testing.T, f *mobeiFixture, edit func(*gameplay.UnionRegistry)) {
	t.Helper()
	_, err := f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
		u, e := gameplay.ReadUnions(r)
		if e != nil {
			return e
		}
		edit(u)
		b, e := json.Marshal(u)
		r.Data["unions"] = b
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMobeiRosterFrozenMembersAndRanks(t *testing.T) {
	f := newMobeiFixture(t)
	s := f.session(0)
	_, err := f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
		b, e := json.Marshal(gameplay.UnionMetadataRegistry{100: &gameplay.UnionMetadata{Trophies: []gameplay.UnionTrophy{{TrophyTid: 160002}, {TrophyTid: 160002}}}})
		r.Data[gameplay.UnionMetadataKey] = b
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	rosterUnionEdit(t, f, func(u *gameplay.UnionRegistry) {
		u.Guilds[100].Level = 4
		m := u.Guilds[100].Members[f.actors[1].ID]
		m.Job = 2
		u.Guilds[100].Members[m.ID] = m
	})
	r := rosterMap(t, f.call(f.ra, s, "getMemberList", map[string]any{"unionId": int64(100)}))
	if r["unionLv"] != int64(4) || len(r["joinMemberInfoList"].([]map[string]any)) != 2 {
		t.Fatal("qualified non-rostered member omitted", r)
	}
	// Actor 1 never joins a slot; it remains a real qualified member.
	if len(rosterMap(t, f.call(f.ra, s, "getSelfTeam", nil))["playerList"].([]gameplay.MobeiPlayer)) != 0 {
		t.Fatal("fabricated roster")
	}
	rank := rosterMap(t, f.call(f.rb, s, "getGroupInfo", nil))
	if rank["myRank"] != int64(1) || rank["myScore"] != int64(900) || len(rank["dataList"].([]any)) != 2 {
		t.Fatal(rank)
	}
	trophies := rank["dataList"].([]any)[0].(map[string]any)["baseData"].(map[string]any)["trophies"].([]any)
	if len(trophies) != 1 || trophies[0].(map[string]any)["count"] != int64(2) {
		t.Fatal("real trophy omitted", trophies)
	}
	rosterUnionEdit(t, f, func(u *gameplay.UnionRegistry) {
		u.Guilds[100].BossWeekDamage = 1
		u.Guilds[200].BossWeekDamage = 999999
	})
	after := rosterMap(t, f.call(f.reopen(), s, "getGroupInfo", nil))
	if !reflect.DeepEqual(rank, after) {
		t.Fatal("frozen score changed after live score edit or reopen")
	}
	b := rosterMap(t, f.call(f.rb, s, "unionBossScore", nil))
	rows := b["infoList"].([]any)[0].(map[string]any)["unionInfos"].([]any)
	if rows[0].(map[string]any)["score"] != int64(900) {
		t.Fatal(b)
	}
	for _, id := range []int64{300, 400, 999} {
		if f.call(f.ra, s, "getMemberList", map[string]any{"unionId": id}).Response.Code == nil {
			t.Fatal("nonparticipant exposed", id)
		}
	}
	for _, data := range []any{nil, map[string]any{}, map[string]any{"unionId": 100, "x": 1}, map[string]any{"unionId": "100"}} {
		if f.call(f.ra, s, "getMemberList", data).Response.Code == nil {
			t.Fatal("malformed accepted", data)
		}
	}
	rosterUnionEdit(t, f, func(u *gameplay.UnionRegistry) {
		m := u.Guilds[100].Members[f.actors[1].ID]
		m.Joined++
		u.Guilds[100].Members[m.ID] = m
	})
	r = rosterMap(t, f.call(f.rb, s, "getMemberList", map[string]any{"unionId": int64(100)}))
	if len(r["joinMemberInfoList"].([]map[string]any)) != 1 {
		t.Fatal("rejoin retained qualification")
	}
	rosterUnionEdit(t, f, func(u *gameplay.UnionRegistry) { delete(u.Guilds, 200) })
	r = rosterMap(t, f.call(f.ra, s, "getUnionList", nil))
	if len(r["unionList"].([]any)) != 0 {
		t.Fatal("dissolved pair leaked")
	}
}

func TestMobeiRosterConcurrentRollbackDay(t *testing.T) {
	f := newMobeiFixture(t)
	s := f.session(0)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := f.ra
			if i%2 == 1 {
				reg = f.rb
			}
			r, e := reg.Dispatch(f.session(0), proto.Request{Sequence: 1, Module: "mobei", Operation: "getGroupInfo"})
			if e != nil {
				errs <- e
			} else if r.Response.Code != nil {
				errs <- errors.New("concurrent rank refused")
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	before := rosterMap(t, f.call(f.ra, s, "getGroupInfo", nil))
	_, err := f.a.Transaction(f.world, func() *storage.Role { return &storage.Role{Account: f.world, Attributes: map[string]any{}} }, func(r *storage.Role) error {
		delete(r.Data, gameplay.MobeiSignupKey)
		return errors.New("forced rollback")
	})
	if err == nil {
		t.Fatal("expected rollback")
	}
	after := rosterMap(t, f.call(f.reopen(), s, "getGroupInfo", nil))
	if !reflect.DeepEqual(before, after) {
		t.Fatal("rollback/reopen lost frozen rank")
	}
	f.now = f.now.Add(8 * time.Hour) // battle stage: qualification read remains available.
	okMobei(t, f.call(f.rb, s, "unionBossScore", nil))
	f.now = f.now.Add(48 * time.Hour) // Monday: no current-day frozen qualification.
	if f.call(f.ra, s, "unionBossScore", nil).Response.Code == nil {
		t.Fatal("old day shown as current")
	}
	r := rosterMap(t, f.call(f.ra, s, "getGroupInfo", nil))
	if len(r["groupList"].([]gameplay.MobeiGroup)) != 0 || r["myScore"] != int64(0) {
		t.Fatal(r)
	}
}

func TestMobeiRosterGroupSelectionAndIdentity(t *testing.T) {
	f := newMobeiFixture(t)
	_, err := f.a.Transaction(f.actors[4].Account, func() *storage.Role { return f.actors[4] }, func(r *storage.Role) error { r.Set(1061, 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	r := rosterMap(t, f.call(f.ra, f.session(0), "getGroupInfo", map[string]any{"groupInfo": map[string]any{"groupType": 1, "groupId": 2}}))
	if len(r["groupList"].([]gameplay.MobeiGroup)) != 2 || r["myRank"] != int64(1) || r["myScore"] != int64(900) {
		t.Fatal(r)
	}
	rows := r["dataList"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["baseData"].(map[string]any)["unionId"] != int64(300) {
		t.Fatal("wrong selected group", r)
	}
	_, err = f.a.Transaction(f.actors[1].Account, func() *storage.Role { return f.actors[1] }, func(r *storage.Role) error { r.Set(1061, 2); return nil })
	if err != nil {
		t.Fatal(err)
	}
	r = rosterMap(t, f.call(f.rb, f.session(0), "getMemberList", map[string]any{"unionId": 100}))
	if len(r["joinMemberInfoList"].([]map[string]any)) != 1 {
		t.Fatal("foreign member leaked")
	}
	rosterUnionEdit(t, f, func(u *gameplay.UnionRegistry) {
		m := u.Guilds[100].Members[f.actors[1].ID]
		m.Account = f.actors[2].Account
		u.Guilds[100].Members[m.ID] = m
	})
	r = rosterMap(t, f.call(f.rb, f.session(0), "getMemberList", map[string]any{"unionId": 100}))
	if len(r["joinMemberInfoList"].([]map[string]any)) != 1 {
		t.Fatal("account mismatch leaked")
	}
}

func TestMobeiRosterOtherSessions(t *testing.T) {
	f := newMobeiFixture(t)
	okMobei(t, f.call(f.ra, f.session(0), "getGroupInfo", nil))
	for _, actor := range []int{2, 4} {
		actor := actor
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: f.b, Engine: f.e, Initialize: user.Initial}}
		m.registerMobeiSignupWorld(reg, f.world, f.unions, f.initU)
		reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
			s.Account = f.actors[actor].Account
			s.RoleID = f.actors[actor].ID
			s.Authenticated = true
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
		})
		srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
		if err != nil {
			t.Fatal(err)
		}
		call := func(seq int64, mod, op string, data any) map[string]any {
			t.Helper()
			b, e := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
			if e != nil {
				t.Fatal(e)
			}
			if e = ws.WriteMessage(websocket.BinaryMessage, b); e != nil {
				t.Fatal(e)
			}
			ws.SetReadDeadline(time.Now().Add(10 * time.Second))
			_, b, e = ws.ReadMessage()
			if e != nil {
				t.Fatal(e)
			}
			var r map[string]any
			if e = msgpack.Unmarshal(b, &r); e != nil {
				t.Fatal(e)
			}
			if gameplayNumber(r[""]) != seq {
				t.Fatal(r)
			}
			return r
		}
		call(1, "user", "login", nil)
		r := call(2, "mobei", "getMemberList", map[string]any{"unionId": 100})
		if actor == 2 && r["code"] != nil {
			t.Fatal("real opponent query refused", r)
		}
		if actor == 4 && r["code"] == nil {
			t.Fatal("cross server read allowed")
		}
		r = call(3, "mobei", "getGroupInfo", nil)
		if r["code"] != nil {
			t.Fatal("socket dead", r)
		}
		b, _ := json.Marshal(r["data"])
		var d map[string]any
		if err = json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		if actor == 2 && (d["myScore"] != float64(800) || d["myRank"] != float64(2)) {
			t.Fatal("opponent frozen rank", d)
		}
		if actor == 4 && len(d["dataList"].([]any)) != 0 {
			t.Fatal("foreign rank leaked", d)
		}
		ws.Close()
		srv.Close()
	}
}

func TestMobeiRosterWebSocketWire(t *testing.T) {
	f := newMobeiFixture(t)
	_, err := f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
		b, e := json.Marshal(gameplay.UnionMetadataRegistry{100: &gameplay.UnionMetadata{Trophies: []gameplay.UnionTrophy{{TrophyTid: 160002}, {TrophyTid: 160002}}}})
		r.Data[gameplay.UnionMetadataKey] = b
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(&gateway.Gateway{Registry: f.ra})
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	binaryFrames := []string{}
	request := func(seq int64, mod, op string, data any) map[string]any {
		t.Helper()
		b, e := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if e != nil {
			t.Fatal(e)
		}
		if e = ws.WriteMessage(websocket.BinaryMessage, b); e != nil {
			t.Fatal(e)
		}
		ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, b, e = ws.ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		binaryFrames = append(binaryFrames, base64.StdEncoding.EncodeToString(b))
		var out map[string]any
		if e = msgpack.Unmarshal(b, &out); e != nil {
			t.Fatal(e)
		}
		if gameplayNumber(out[""]) != seq {
			t.Fatal("unexpected push", out)
		}
		return out
	}
	request(1, "user", "login", nil)
	for i, op := range []string{"getGroupInfo", "getUnionList", "getMemberList", "unionBossScore"} {
		var data any
		if op == "getMemberList" {
			data = map[string]any{"unionId": 100}
		}
		if r := request(int64(i+2), "mobei", op, data); r["code"] != nil {
			t.Fatal(r)
		}
	}
	if r := request(6, "mobei", "getMemberList", map[string]any{"unionId": 400}); r["code"] == nil {
		t.Fatal("foreign accepted")
	}
	if r := request(7, "mobei", "getUnionList", nil); r["code"] != nil {
		t.Fatal("connection lost")
	}
	f.now = f.now.Add(56 * time.Hour)
	if r := request(8, "mobei", "unionBossScore", nil); r["code"] == nil {
		t.Fatal("unfrozen nonpreparation accepted")
	}
	if r := request(9, "mobei", "getUnionList", nil); r["code"] != nil {
		t.Fatal("refusal killed connection")
	}
	if path := os.Getenv("MOBEI_ROSTER_WIRE_OUT"); path != "" {
		b, e := json.Marshal(binaryFrames)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
