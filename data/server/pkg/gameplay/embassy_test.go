package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestEmbassyRelationsLettersAndPrivateChat(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 10, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	var level, giant int64
	for _, row := range cfg.Tables["Leader"] {
		if row.N("leader_age") == 501 {
			level = row.N("tid")
			break
		}
	}
	giant = cfg.Tables["Giant"][0].N("tid")
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := map[string]func() *storage.Role{}
	for i, name := range []string{"envoy-a", "envoy-b", "envoy-c"} {
		id := int64(i + 101)
		initial[name] = func() *storage.Role {
			r := &storage.Role{Account: name, ID: id, Attributes: map[string]any{}}
			r.Set(1061, 1)
			r.Set(5001, level)
			r.Set(Key(2004, 5032), 1)
			r.Set(Key(1022, giant), 1)
			r.Set(Key(2022, giant), 1)
			r.Set(Key(8022, giant), 101)
			r.Set(Key(13005, 101000), 1000)
			r.Set(Key(13005, 110270), 2)
			for _, peer := range []int64{101, 102, 103} {
				r.Set(Key(11067, peer), 1)
				r.Set(Key(12067, peer), 1)
			}
			return r
		}
		if _, err = s.LoadOrCreate(name, initial[name]); err != nil {
			t.Fatal(err)
		}
	}
	call := func(actor, target, op string, args map[string]any, ok bool) any {
		t.Helper()
		var data any
		_, err := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var peer *storage.Role
			if target != "" {
				peer = rs[target]
			}
			var er error
			data, er = e.EmbassyCommand(rs[actor], peer, op, args)
			return er
		})
		if (err == nil) != ok {
			t.Fatal(op, err)
		}
		return data
	}
	call("envoy-a", "", "enterMyRoom", map[string]any{"clearPropData": false}, true)
	call("envoy-a", "", "unlockSeat", map[string]any{"seatId": int64(6)}, true)
	call("envoy-a", "", "unlockSeat", map[string]any{"seatId": int64(6)}, true)
	call("envoy-a", "envoy-b", "apply", map[string]any{"myGiantId": giant}, true)
	if len(call("envoy-b", "", "getApplyList", nil, true).([]any)) != 1 {
		t.Fatal("incoming missing")
	}
	call("envoy-b", "envoy-a", "agreeApply", map[string]any{"myGiantId": giant}, true)
	call("envoy-b", "envoy-a", "agreeApply", map[string]any{"myGiantId": giant}, false)
	call("envoy-a", "envoy-b", "changeGiant", map[string]any{"myNewGiant": giant}, true)
	call("envoy-a", "envoy-b", "writeMessage", map[string]any{"content": "你好，使者已到达。"}, true)
	call("envoy-a", "envoy-b", "writeMessage", map[string]any{"content": "你好，使者已到达。"}, true)
	a, _ := s.LoadOrCreate("envoy-a", initial["envoy-a"])
	b, _ := s.LoadOrCreate("envoy-b", initial["envoy-b"])
	if Get(a, Key(13005, 101000)) != 950 || Get(a, Key(13005, 110270)) != 1 {
		t.Fatal("duplicate cost")
	}
	bs, _ := ReadEmbassy(b)
	rel := bs.Relations[a.ID]
	id := bs.Unread[a.ID]
	if id == "" {
		t.Fatal("unread missing")
	}
	call("envoy-b", "envoy-a", "readMessage", map[string]any{"messageId": id}, true)
	data := call("envoy-b", "envoy-a", "messageRecordList", map[string]any{"seatId": rel.Seat}, true).(map[string]any)
	if len(data["msgRecordList"].([]EmbassyLetter)) != 1 {
		t.Fatal("letter duplicated")
	}
	call("envoy-a", "envoy-b", "otherMessageRecordList", map[string]any{"otherPlayerId": a.ID, "seatId": rel.Seat}, true)
	call("envoy-c", "envoy-b", "otherMessageRecordList", map[string]any{"otherPlayerId": a.ID, "seatId": rel.Seat}, false)
	wire := "1019-101,102"
	scope, _ := e.ChatScope(a, wire)
	room := ChatInitial(scope)
	if _, _, err = e.ChatPrivateSend(room, a, b, wire, "朋友私聊", 1); err != nil {
		t.Fatal("embassy exception", err)
	}
	call("envoy-a", "envoy-b", "removeRelation", nil, true)
	a, _ = s.LoadOrCreate("envoy-a", initial["envoy-a"])
	b, _ = s.LoadOrCreate("envoy-b", initial["envoy-b"])
	if _, _, err = e.ChatPrivateSend(room, a, b, wire, "应当拒绝", 1); !IsRefusal(err) {
		t.Fatal("removed friend exception", err)
	}
	call("envoy-a", "envoy-b", "apply", map[string]any{"myGiantId": giant}, false)
	now = now.Add(25 * time.Hour)
	call("envoy-a", "envoy-b", "apply", map[string]any{"myGiantId": giant}, true)
	call("envoy-b", "envoy-a", "rejectApply", nil, true)
	call("envoy-a", "envoy-b", "apply", map[string]any{"myGiantId": giant}, true)
	call("envoy-a", "envoy-b", "cancelApply", nil, true)
	if len(call("envoy-b", "", "getApplyList", nil, true).([]any)) != 0 {
		t.Fatal("cancel not paired")
	}
}
