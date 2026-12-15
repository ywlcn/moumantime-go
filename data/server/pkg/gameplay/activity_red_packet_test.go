package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestActivityRedPacketTransactions(t *testing.T) {
	e, owner := swordFixture(t)
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now, 0) }
	stamp := time.Now().UnixNano()
	owner.Account = fmt.Sprintf("activity-packet-%d-owner", stamp)
	owner.ID = stamp / 1000
	owner.Set(1061, stamp/1000)
	owner.Set(Key(13005, 129004), 30)
	st, _ := e.swordState(owner)
	st.Entity = &swordEntity{Mate: 103000, Items: map[int64]int64{}, Paint: [16]swordCell{{Level: 10}, {Level: 10}}}
	writePrivate(owner, "cast-sword:v1", st)
	world := fmt.Sprintf("activity-packet-%d-world", stamp)
	member := fmt.Sprintf("activity-packet-%d-member", stamp)
	scope, _ := e.ChatScope(owner, "3-839")
	noticeScope, _ := e.ChatScope(owner, "1005-839")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, er = storage.OpenConfig(cfg)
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
	makers := map[string]func() *storage.Role{owner.Account: func() *storage.Role { return owner }, member: func() *storage.Role {
		r := teamPveTestRole(t, e, owner.ID+1, member)
		r.Set(1061, Get(owner, 1061))
		r.Set(Key(2004, 8031), 1)
		r.Set(Key(13005, 101000), 0)
		return r
	}, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000923, Account: world, Attributes: map[string]any{}}
	}, scope: func() *storage.Role { return ChatInitial(scope) }}
	makers[noticeScope] = func() *storage.Role { return ChatInitial(noticeScope) }
	for account, maker := range makers {
		if _, er := a.LoadOrCreate(account, maker); er != nil {
			t.Fatal(er)
		}
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	id := fmt.Sprintf("839:%d:%d:1", st.Period, owner.ID)
	query := func(s *storage.Store, produce, abort bool) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			who := member
			if produce {
				who = owner.Account
			}
			var er error
			out, er = e.LimitedReceipt(rs[who], nonce, 1, "activity-packet", produce, func(r *storage.Role) (any, error) {
				if produce {
					out, er := e.CastSword(r, "move", gameconfig.Row{"direction": int64(3)})
					if er != nil {
						return nil, er
					}
					if er = e.PublishCastSwordPackets(rs[world], r, rs[scope], rs[noticeScope]); er != nil {
						return nil, er
					}
					return out, nil
				}
				return e.ActivityRedPacket(rs[world], r, 839, id, true)
			})
			if er != nil {
				return er
			}
			if abort {
				return errors.New("forced rollback")
			}
			return nil
		})
		return out, er
	}
	if _, er := query(a, true, true); er == nil {
		t.Fatal("producer rollback missing")
	}
	r, _ := b.LoadOrCreate(owner.Account, makers[owner.Account])
	if Get(r, Key(13005, 129004)) != 30 {
		t.Fatal("rollback energy")
	}
	rolledBackRoom, _ := b.LoadOrCreate(noticeScope, makers[noticeScope])
	if rows, _, err := ChatRead(rolledBackRoom, 0); err != nil || len(rows) != 0 {
		t.Fatal("rolled back merge announced", rows, err)
	}
	parallel := func(produce bool) {
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := a
				if i%2 == 1 {
					s = b
				}
				if _, er := query(s, produce, false); er != nil {
					t.Error(er)
				}
			}(i)
		}
		wg.Wait()
	}
	parallel(true)
	r, _ = b.LoadOrCreate(owner.Account, makers[owner.Account])
	if Get(r, Key(13005, 129004)) != 29 {
		t.Fatal("duplicate merge energy")
	}
	if _, er := query(a, false, true); er == nil {
		t.Fatal("claim rollback")
	}
	parallel(false)
	draw, er := query(a, false, false)
	if er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(member, makers[member])
	if Get(r, Key(13005, 101000)) != 5 {
		t.Fatal("award not once")
	}
	room, _ := c.LoadOrCreate(scope, makers[scope])
	messages, _, er := ChatRead(room, 0)
	if er != nil || len(messages) != 1 || messages[0].ExtraParams != id {
		t.Fatal("merge chat duplicate")
	}
	notice, _ := c.LoadOrCreate(noticeScope, makers[noticeScope])
	announcements, _, er := ChatRead(notice, 0)
	if er != nil || len(announcements) != 1 || announcements[0].ExtraParams != id || announcements[0].ContentType != 21 || announcements[0].RoomID != "1005-839" || announcements[0].SenderID != owner.ID {
		t.Fatal("merge marquee missing/duplicate after reopen", announcements, er)
	}
	var opened, state, repeat, expired any
	_, er = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		w, m := rs[world], rs[member]
		var er error
		opened, er = e.ActivityRedPacket(w, rs[owner.Account], 839, id, false)
		if er != nil {
			return er
		}
		state, er = e.ActivityRedPacketState(w, m)
		if er != nil {
			return er
		}
		repeat, er = e.ActivityRedPacket(w, m, 839, id, true)
		if er != nil || repeat.(map[string]any)["ret"] != int64(146) {
			return errors.New("duplicate claim ret")
		}
		now += 3600
		expired, er = e.ActivityRedPacket(w, rs[owner.Account], 839, id, true)
		if er != nil || expired.(map[string]any)["ret"] != int64(145) {
			return errors.New("expiry ret")
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(map[string]any{"draw": draw, "open": opened, "state": state, "repeat": repeat, "expired": expired, "chat": messages[0], "params": castSwordParams(), "unique": castSwordUnique()}, "", "  ")
		if er = os.WriteFile(filepath.Join(d, "activity-packet-wire.json"), raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	t.Logf("dualStore=%v actual10+10->11 move; 12 merge +12 claims; energy30->29 reward0->5; rollback/reopen PASS", a != b)
}
func TestActivityRedPacketCapsAndScope(t *testing.T) {
	e, owner := swordFixture(t)
	w := &storage.Role{Attributes: map[string]any{}}
	scope, _ := e.ChatScope(owner, "3-839")
	room := ChatInitial(scope)
	st, _ := e.swordState(owner)
	st.FullMerges = 1
	writePrivate(owner, "cast-sword:v1", st)
	if er := e.PublishCastSwordPackets(w, owner, room); er != nil {
		t.Fatal(er)
	}
	id := fmt.Sprintf("839:%d:%d:1", st.Period, owner.ID)
	for i := 0; i < 10; i++ {
		r := teamPveTestRole(t, e, 900+int64(i), fmt.Sprint("activity-packet-cap", i))
		r.Set(1061, 1)
		r.Set(Key(2004, 8031), 1)
		before := Get(r, Key(13005, 101000))
		out, er := e.ActivityRedPacket(w, r, 839, id, true)
		if er != nil || out.(map[string]any)["ret"] != int64(0) || Get(r, Key(13005, 101000)) != before+5 {
			t.Fatalf("claim %d %v %v", i, out, er)
		}
	}
	r := teamPveTestRole(t, e, 911, "activity-packet-cap-extra")
	r.Set(1061, 1)
	r.Set(Key(2004, 8031), 1)
	out, er := e.ActivityRedPacket(w, r, 839, id, true)
	if er != nil || out.(map[string]any)["ret"] != int64(147) {
		t.Fatal("pool overclaimed")
	}
	r.Set(1061, 2)
	if _, er = e.ActivityRedPacket(w, r, 839, id, false); !IsRefusal(er) {
		t.Fatal("foreign server")
	}
	r.Set(1061, 1)
	st, _ = e.swordState(owner)
	st.FullMerges++
	writePrivate(owner, "cast-sword:v1", st)
	e.PublishCastSwordPackets(w, owner, room)
	id = fmt.Sprintf("839:%d:%d:2", st.Period, owner.ID)
	day, _ := e.activityPacketDaily(r)
	day.Count = 10
	writePrivate(r, activityPacketKey, day)
	out, er = e.ActivityRedPacket(w, r, 839, id, true)
	if er != nil || out.(map[string]any)["ret"] != int64(148) {
		t.Fatal("daily cap")
	}
	r.Set(Key(2004, 8031), 0)
	if _, er = e.ActivityRedPacket(w, r, 839, id, false); !IsRefusal(er) {
		t.Fatal("locked activity")
	}
}
