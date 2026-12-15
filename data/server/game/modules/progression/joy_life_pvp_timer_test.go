package progression

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifeTimerCommittedMidnightAndVariantPushes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 15, 59, 50, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, er = storage.OpenConfig(path)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	s := open()
	defer s.Close()
	prefix := fmt.Sprintf("joy-timer-push-%d", time.Now().UnixNano())
	world := prefix + "w"
	day := (now.Unix() + 28800) / 86400
	period := (day-(day+3)%7)*86400 - 28800
	round := (now.Unix()+28800)/86400 - (period+28800)/86400 + 1
	base := time.Now().UnixMilli() * 100
	initWorld := func() *storage.Role {
		return &storage.Role{Account: world, ID: 9000000000003, Attributes: map[string]any{}}
	}
	sessions := map[int64]*message.Session{}
	inits := map[string]func() *storage.Role{world: initWorld}
	for _, activity := range []int64{814, 816, 817} {
		account := fmt.Sprintf("%s-%d", prefix, activity)
		id := base + activity
		sessions[activity] = &message.Session{Authenticated: true, Account: account, RoleID: id}
		inits[account] = func() *storage.Role {
			return &storage.Role{Account: account, ID: id, Attributes: map[string]any{"1061": int64(1), "16180": activity}}
		}
	}
	_, err = s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		w := rs[world]
		w.Data = map[string]json.RawMessage{}
		for activity, session := range sessions {
			key, mountKey, camp := "joy-life:pvp:v1:1", "joy-life:mounts:v1:1", int64(1)
			if activity != 814 {
				key = fmt.Sprintf("joy-life:civilization:%d:pvp:v1:1", activity)
				mountKey = fmt.Sprintf("joy-life:civilization:%d:mounts:v1:1", activity)
				camp = 101
				if activity == 817 {
					camp = 201
				}
			}
			// Persisted presence fixture; no score or reward is fabricated.
			r := &gameplay.JoyLifePVPRound{Round: round, SeizeMS: now.UnixMilli(), Members: map[int64]*gameplay.JoyLifePVPParticipant{session.RoleID: {ID: session.RoleID, Camp: camp, Place: 5, Active: true, Visible: true, LastMS: now.UnixMilli(), Property: map[string]any{"hp": 100}}}, Eligible: map[int64]bool{session.RoleID: true}}
			book := &gameplay.JoyLifePVPBook{Period: period, Rounds: map[int64]*gameplay.JoyLifePVPRound{round: r}}
			mount := &gameplay.JoyLifeMountWorld{Period: period, Members: map[int64]*gameplay.JoyLifeMountMember{session.RoleID: {ID: session.RoleID, Account: session.Account, Sect: camp, Rank: 1}}}
			var er error
			w.Data[key], er = json.Marshal(book)
			if er != nil {
				return er
			}
			w.Data[mountKey], er = json.Marshal(mount)
			if er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reopened := open()
	defer reopened.Close()
	c := &message.Context{Store: reopened, Engine: e, Initialize: func(a string) *storage.Role {
		if init := inits[a]; init != nil {
			return init()
		}
		return &storage.Role{Account: a, Attributes: map[string]any{}}
	}}
	now = now.Add(11 * time.Second)
	if err = advanceJoyLifePVPTimer(context.Background(), c, world); err != nil {
		t.Fatal(err)
	}
	ordinaryWindow := *sessions[814]
	if pushes := c.Drain(&ordinaryWindow); len(pushes) != 1 || pushes[0].OpCode != 214179 {
		t.Fatal("ordinary end push missing", pushes)
	}
	// A slow second window cannot consume an event after its role changed server.
	_, err = s.Transaction(sessions[814].Account, inits[sessions[814].Account], func(r *storage.Role) error { r.Set(1061, 2); return nil })
	if err != nil {
		t.Fatal(err)
	}
	// An account that switched variants must not receive its old activity's end.
	_, err = s.Transaction(sessions[816].Account, inits[sessions[816].Account], func(r *storage.Role) error { r.Set(16180, 817); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for activity, session := range sessions {
		pushes := c.Drain(session)
		if activity == 814 || activity == 816 {
			if len(pushes) != 0 {
				t.Fatal("old variant push leaked", pushes)
			}
			continue
		}
		if len(pushes) != 1 || pushes[0].OpCode != 214179 {
			t.Fatal("midnight end missing", activity, pushes)
		}
		if pushes[0].Data.(map[string]any)["activityData"].(map[string]any)["showEnd"] != true {
			t.Fatal("end wire missing")
		}
	}
	if err = advanceJoyLifePVPTimer(context.Background(), c, world); err != nil {
		t.Fatal(err)
	}
	for _, session := range sessions {
		if len(c.Drain(session)) != 0 {
			t.Fatal("duplicate end notification")
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err = advanceJoyLifePVPTimer(cancelled, c, world); !errors.Is(err, context.Canceled) {
		t.Fatal("timer ignores cancellation", err)
	}
}
