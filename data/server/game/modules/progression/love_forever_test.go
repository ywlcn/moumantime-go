package progression

import (
	"encoding/json"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestLoveForeverRoutesPushAndReplay(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := storage.New(t.TempDir())
	defer st.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerLoveForeverWorld(reg, "love-route-world")
	sessions := []*message.Session{}
	for i, acc := range []string{"love-route-a", "love-route-b"} {
		r, er := st.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
			r.ID = int64(5501 + i)
			r.Set(gameplay.Key(2004, 8002), 1)
			r.Set(1061, 1)
			return e.Grant(r, gameplay.NewAward(), 157003, 10)
		})
		if er != nil {
			t.Fatal(er)
		}
		sessions = append(sessions, &message.Session{Account: acc, RoleID: r.ID, Authenticated: true})
	}
	seq := int64(0)
	call := func(s *message.Session, op string, x map[string]any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "loveForever", Operation: op, Data: x})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	base := func() map[string]any { return map[string]any{"activityId": 855} }
	for _, op := range []string{"syncData", "enter", "like", "getFriendList", "getFriendById", "sendGift", "lookGiftBag", "getGiftBag", "getSettleShowReward", "getShowList", "getShowDetail", "joinShow", "getMeetingReward", "getMeetingRewardBatch", "getBarrage"} {
		x := base()
		x["extra"] = 1
		if call(sessions[0], op, x).Response.Code == nil {
			t.Fatal("unknown field", op)
		}
	}
	for _, s := range sessions {
		out := call(s, "enter", base())
		if out.Response.Code != nil {
			t.Fatal(out)
		}
		found := false
		for _, p := range out.Pushes {
			found = found || p.OpCode == 51730003
		}
		if !found {
			t.Fatal("missing sync push")
		}
	}
	x := base()
	x["targetPlayerId"] = sessions[1].RoleID
	x["giftId"] = 157003
	x["giftNum"] = 1
	x["blessing"] = nil
	x["doubleCheck"] = false
	out := call(sessions[0], "sendGift", x)
	if out.Response.Code != nil {
		t.Fatal(out)
	}
	created := 0
	for _, p := range out.Pushes {
		if p.OpCode == 51730010 {
			created++
		}
	}
	if created != 1 {
		t.Fatal("new meeting push", created)
	}
	seq--
	repeat := call(sessions[0], "sendGift", x)
	if repeat.Response.Code != nil {
		t.Fatal(repeat)
	}
	for _, p := range repeat.Pushes {
		if p.OpCode == 51730010 {
			t.Fatal("receipt repeated meeting notification")
		}
	}
	seq--
	x["giftNum"] = 2
	if call(sessions[0], "sendGift", x).Response.Code == nil {
		t.Fatal("changed fingerprint")
	}
	list := call(sessions[0], "getShowList", base())
	if list.Response.Code != nil {
		t.Fatal(list)
	}
	shows := list.Response.Data.(map[string]any)["meetingList"].([]any)
	if len(shows) != 1 {
		t.Fatal("missing created meeting")
	}
	showID := shows[0].(map[string]any)["showId"].(int64)
	query := base()
	query["showId"] = showID
	empty := call(sessions[0], "getShowDetail", query)
	if empty.Response.Code != nil {
		t.Fatal(empty)
	}
	if ids, ok := empty.Response.Data.(map[string]any)["ridList"].([]int64); !ok || ids == nil || len(ids) != 0 {
		t.Fatal("empty observation scene requires ridList array", empty.Response.Data)
	}
	join := base()
	join["showId"] = showID
	join["attendAll"] = false
	if joined := call(sessions[1], "joinShow", join); joined.Response.Code != nil {
		t.Fatal(joined)
	}
	filled := call(sessions[0], "getShowDetail", query)
	if filled.Response.Code != nil {
		t.Fatal(filled)
	}
	if ids, ok := filled.Response.Data.(map[string]any)["ridList"].([]int64); !ok || len(ids) != 1 || ids[0] != sessions[1].RoleID {
		t.Fatal("observation scene lost committed attendee", filled.Response.Data)
	}
	self := call(sessions[1], "getShowDetail", query)
	if self.Response.Code != nil {
		t.Fatal(self)
	}
	if ids, ok := self.Response.Data.(map[string]any)["ridList"].([]int64); !ok || ids == nil || len(ids) != 0 || self.Response.Data.(map[string]any)["meJoin"] != true {
		t.Fatal("viewer must use reserved self seat", self.Response.Data)
	}
	if path := os.Getenv("LOVE_SHOW_WIRE_OUT"); path != "" {
		raw, er := json.Marshal(map[string]any{"empty": empty.Response.Data, "filled": filled.Response.Data, "self": self.Response.Data, "selfViewer": sessions[1].RoleID, "viewer": sessions[0].RoleID})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	r, err := st.LoadOrCreate(sessions[0].Account, func() *storage.Role { return user.Initial(sessions[0].Account) })
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 157003)) != 9 {
		t.Fatal("duplicate wire debit", err)
	}
	x = base()
	x["isUnion"] = false
	if out = call(sessions[0], "getFriendList", x); out.Response.Code != nil {
		t.Fatal(out)
	}
	if len(out.Response.Data.(map[string]any)["donateList"].([]any)) != 1 {
		t.Fatal("real participant list")
	}
	if err = e.LoveForeverUISetting(r, 5182, 1); !gameplay.IsRefusal(err) {
		t.Fatal("premature batch preference")
	}
	r.Set(3182, 3)
	if err = e.LoveForeverUISetting(r, 5182, 1); err != nil {
		t.Fatal(err)
	}
	if err = e.LoveForeverUISetting(r, 10182, 100); !gameplay.IsRefusal(err) {
		t.Fatal("score writable")
	}
}
