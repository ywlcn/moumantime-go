package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestUnionMembershipConstructionAndPermissions(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	ctx := &message.Context{Store: store, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}}
	reg := game.New(ctx).Registry
	makeRole := func(account string) *message.Session {
		r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(gameplay.Key(13005, 101000), 1000)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	}
	a, b := makeRole("union-leader"), makeRole("union-member")
	call := func(s *message.Session, op string, data any, success bool) any {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "union", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s: %v %v", op, err, out.Response.Code)
		}
		return out.Response.Data
	}
	load := func(s *message.Session) *storage.Role {
		r, err := store.LoadOrCreate(s.Account, func() *storage.Role { return user.Initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call(a, "create", map[string]any{"name": "测试联盟", "flag": uint8(1), "declare": "共同发展", "randAdd": false}, true)
	id := gameplay.Get(load(a), 1052)
	if id == 0 || gameplay.Get(load(a), gameplay.Key(13005, 101000)) != 500 {
		t.Fatal("union create cost or membership wrong")
	}
	call(a, "create", map[string]any{"name": "重复联盟", "flag": int64(1), "declare": "共同发展"}, false)
	call(b, "askJoin", map[string]any{"unionId": id}, true)
	if gameplay.Get(load(b), 1052) != 0 {
		t.Fatal("application autojoined closed union")
	}
	call(b, "agreeJoin", map[string]any{"roleId": b.RoleID}, false)
	call(a, "agreeJoin", map[string]any{"roleId": b.RoleID}, true)
	if gameplay.Get(load(b), 1052) != id || gameplay.Get(load(a), 11052) != 2 {
		t.Fatal("union member state not synchronized")
	}
	oldCards := gameplay.Get(load(a), gameplay.Key(13005, 110063))
	call(b, "setJob", map[string]any{"toRoleId": a.RoleID, "job": int64(4)}, false)
	call(a, "setJob", map[string]any{"toRoleId": b.RoleID, "job": int64(1)}, false)
	call(a, "setJob", map[string]any{"toRoleId": b.RoleID, "job": int64(2)}, false)
	call(a, "setJob", map[string]any{"toRoleId": b.RoleID, "job": int64(7)}, false)
	call(a, "setJob", map[string]any{"toRoleId": b.RoleID, "job": int64(3)}, true)
	if gameplay.Get(load(b), 1051) != 3 || gameplay.Get(load(a), 14052) != 1 {
		t.Fatal("appointment or shared officer counts missing")
	}
	call(a, "setJob", map[string]any{"toRoleId": b.RoleID, "job": int64(3)}, false)
	call(a, "setJob", map[string]any{"toRoleId": b.RoleID, "job": int64(4)}, true)
	call(a, "confirmEnter", nil, true)
	call(a, "confirmEnter", nil, true)
	if gameplay.Get(load(a), gameplay.Key(13005, 110063)) != oldCards+1 || gameplay.Get(load(a), 8051) != 1 {
		t.Fatal("welcome reward repeated or popup not acknowledged")
	}
	call(a, "confirmPopupJob", nil, true)
	call(a, "confirmPopupLevel", nil, true)
	if gameplay.Get(load(a), 10051) != 1 || gameplay.Get(load(a), 9051) != 1 {
		t.Fatal("union guidance acknowledgement missing")
	}
	call(b, "build", map[string]any{"type": uint8(1), "isAd": false}, true)
	call(b, "build", map[string]any{"type": int64(1), "isAd": true}, true)
	call(b, "build", map[string]any{"type": int64(1), "isAd": true}, true)
	call(b, "build", map[string]any{"type": int64(1), "isAd": true}, false)
	if gameplay.Get(load(a), 4052) != 600 || gameplay.Get(load(b), 3051) != 300 || gameplay.Get(load(b), gameplay.Key(13005, 101003)) != 300 {
		t.Fatal("construction rewards or shared experience missing")
	}
	call(b, "kick", map[string]any{"toRoleId": a.RoleID}, false)
	call(a, "leave", nil, false)
	call(a, "transLeader", map[string]any{"toRoleId": b.RoleID}, true)
	if gameplay.Get(load(a), 1051) != 4 || gameplay.Get(load(b), 1051) != 1 {
		t.Fatal("leadership transfer incomplete")
	}
	call(b, "kick", map[string]any{"toRoleId": a.RoleID}, true)
	if gameplay.Get(load(a), 1052) != 0 || gameplay.Get(load(b), 11052) != 1 {
		t.Fatal("kick left stale membership")
	}
	call(a, "askJoin", map[string]any{"unionId": id}, false)
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = store
	info := call(b, "getUnionDetail", map[string]any{"unionId": id}, true).(map[string]any)
	if info["leader"] != b.RoleID || len(info["members"].([]any)) != 1 {
		t.Fatal("guild lost after restart")
	}
	now = now.Add(24 * time.Hour)
	call(b, "config", map[string]any{"randJoin": true}, true)
	call(a, "randomJoin", nil, true)
	if gameplay.Get(load(a), 1052) != id {
		t.Fatal("random join failed")
	}
	call(b, "build", map[string]any{"type": int64(1), "isAd": true}, true)
	if gameplay.Get(load(a), 25052) != 1 || gameplay.Get(load(b), 22051) != 1 || gameplay.Get(load(b), 4052) != 800 {
		t.Fatal("daily construction reset or cumulative experience incorrect")
	}
	call(b, "modify", map[string]any{"notice": "每日共同建设", "carriage": int64(0)}, true)
	if load(a).Attributes["7052"] != "每日共同建设" {
		t.Fatal("union notice not synchronized")
	}
	// Exercise research help through the actual router and multi-role store,
	// including the compact integer width produced by the client encoder.
	_, err = store.Transaction(a.Account, func() *storage.Role { return user.Initial(a.Account) }, func(r *storage.Role) error {
		r.Set(3012, cfg.Tables["Tech"][0].N("tid"))
		r.Set(4012, now.Unix())
		r.Set(5012, now.Unix()+3600)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	techCall := func(s *message.Session, op string, data any, success bool) any {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: 20, Module: "tech", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s: %v %v", op, err, out.Response.Code)
		}
		return out.Response.Data
	}
	techCall(a, "unionAid", map[string]any{"type": uint8(0)}, true)
	if gameplay.Get(load(b), 23051) != 1 {
		t.Fatal("member help red dot not committed")
	}
	techCall(b, "aidOthers", nil, true)
	if gameplay.Get(load(a), 5012) != now.Unix()+3540 {
		t.Fatal("owner research timer not committed")
	}
	updates, err := ctx.PollChanges(a)
	if err != nil || len(updates) == 0 {
		t.Fatal("online owner received no changed snapshot")
	}
	techCall(b, "aidOthers", nil, false)
	if gameplay.Get(load(a), 5012) != now.Unix()+3540 {
		t.Fatal("repeated help changed timer")
	}
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = store
	list := techCall(a, "getAidList", nil, true).([]map[string]any)
	if len(list) != 1 || list[0]["count"] != int64(1) || list[0]["time"] != int64(60) {
		t.Fatal("help request lost on reload")
	}
}
