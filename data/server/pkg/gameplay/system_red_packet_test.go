package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSystemRedPacketTransactions(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var er error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			st, er = storage.OpenConfig(cfg)
		} else {
			st, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return st
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	stamp := time.Now().UnixNano()
	acc := fmt.Sprintf("system-packet-%d-owner", stamp)
	other := fmt.Sprintf("system-packet-%d-member", stamp)
	world := fmt.Sprintf("system-packet-%d-world", stamp)
	r := teamPveTestRole(t, e, stamp/1000, acc)
	r.Set(1061, stamp/1000)
	r.Set(Key(13005, 122508), 10000)
	var pending []SystemPacketPending
	for i := 0; i < 10000; i++ {
		if _, er := e.UseItem(r, 122508, 1, []int64{}, []int64{}); er != nil {
			t.Fatal(er)
		}
		pending, _ = e.SystemRedPacketPending(r)
		if len(pending) > 0 {
			break
		}
	}
	if len(pending) != 1 {
		t.Fatal("real box draw did not produce pending")
	}
	if Get(r, Key(13005, 122508)) >= 10000 {
		t.Fatal("box not consumed")
	}
	id := pending[0].PacketID
	scope, er := e.ChatScope(r, "1-")
	if er != nil {
		t.Fatal(er)
	}
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return r }, other: func() *storage.Role {
		m := teamPveTestRole(t, e, r.ID+1, other)
		m.Set(1061, Get(r, 1061))
		m.Set(Key(13005, 101000), 0)
		return m
	}, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000891, Account: world, Attributes: map[string]any{}}
	}, scope: func() *storage.Role { return ChatInitial(scope) }}
	for account, maker := range makers {
		if _, er := a.LoadOrCreate(account, maker); er != nil {
			t.Fatal(er)
		}
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	query := func(st *storage.Store, send, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			who, op := other, "draw"
			if send {
				who, op = acc, "send"
			}
			var er error
			out, er = e.LimitedReceipt(rs[who], nonce, 1, "system-packet-"+op, id, func(r *storage.Role) (any, error) { return e.SystemRedPacket(rs[world], r, rs[scope], op, id, 1) })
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
	if _, er = query(a, true, true); er == nil {
		t.Fatal("send rollback missing")
	}
	rr, _ := b.LoadOrCreate(acc, makers[acc])
	if p, _ := e.SystemRedPacketPending(rr); len(p) != 1 {
		t.Fatal("pending lost on rollback")
	}
	sent, er := query(a, true, false)
	if er != nil {
		t.Fatal(er)
	}
	if _, er = query(a, false, true); er == nil {
		t.Fatal("draw rollback missing")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if _, er := query(st, false, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	draw, er := query(a, false, false)
	if er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	rr, er = c.LoadOrCreate(other, makers[other])
	if er != nil {
		t.Fatal(er)
	}
	amount := Get(rr, Key(13005, 101000))
	if amount < 58 || amount > 666 || Get(rr, Key(62001, 1)) != 1 {
		t.Fatalf("wrong award %d", amount)
	}
	room, _ := c.LoadOrCreate(scope, makers[scope])
	messages, _, er := ChatRead(room, 0)
	if er != nil || len(messages) != 1 || messages[0].ExtraParams != id || messages[0].ContentType != 29 {
		t.Fatal("shared packet chat contract")
	}
	var opened any
	_, er = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var er error
		opened, er = e.SystemRedPacket(rs[world], rs[other], nil, "open", id, 0)
		if er != nil {
			return er
		}
		if _, er = e.SystemRedPacket(rs[world], rs[other], nil, "draw", id, 0); !IsRefusal(er) {
			return errors.New("repeat draw granted")
		}
		if _, er = e.SystemRedPacket(rs[world], rs[acc], nil, "send", id, 1); !IsRefusal(er) {
			return errors.New("repeat share")
		}
		now += 3600
		if _, er = e.SystemRedPacket(rs[world], rs[acc], nil, "draw", id, 0); !IsRefusal(er) {
			return errors.New("expired draw")
		}
		now += 86400
		return e.SystemRedPacketDaily(rs[other])
	})
	if er != nil {
		t.Fatal(er)
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(map[string]any{"pending": pending, "send": sent, "draw": draw, "open": opened, "chat": messages[0]}, "", "  ")
		if er = os.WriteFile(filepath.Join(d, "system-packet-wire.json"), raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	t.Logf("dualStore=%v real box->pending->send/chat->12 duplicate draws; award=%d; rollback/reopen/expiry/day reset PASS", a != b, amount)
}
func TestSystemRedPacketFinitePoolAndAbandon(t *testing.T) {
	e := teamPveTestEngine(t)
	w := &storage.Role{Attributes: map[string]any{}}
	owner := teamPveTestRole(t, e, 401, "packet-limit-owner")
	owner.Set(1061, 44)
	if er := e.SystemRedPacketProduce(owner, 1, 101000, 6666); er != nil {
		t.Fatal(er)
	}
	pending, _ := e.SystemRedPacketPending(owner)
	id := pending[0].PacketID
	if _, er := e.SystemRedPacket(w, owner, nil, "abandon", id, 0); er != nil {
		t.Fatal(er)
	}
	if _, er := e.SystemRedPacket(w, owner, nil, "abandon", id, 0); !IsRefusal(er) {
		t.Fatal("repeat abandon")
	}
	e.SystemRedPacketProduce(owner, 1, 101000, 6666)
	pending, _ = e.SystemRedPacketPending(owner)
	id = pending[0].PacketID
	scope, _ := e.ChatScope(owner, "1-")
	room := ChatInitial(scope)
	if _, er := e.SystemRedPacket(w, owner, room, "send", id, 1); er != nil {
		t.Fatal(er)
	}
	slots, _ := e.systemPacketSlots(1)
	want := int64(0)
	for _, v := range slots {
		want += v.Count
	}
	total := int64(0)
	for i := 0; i < 30; i++ {
		r := teamPveTestRole(t, e, 500+int64(i), fmt.Sprint("packet", i))
		r.Set(1061, 44)
		before := Get(r, Key(13005, 101000))
		if _, er := e.SystemRedPacket(w, r, nil, "draw", id, 0); er != nil {
			t.Fatal(er)
		}
		total += Get(r, Key(13005, 101000)) - before
	}
	if total != want {
		t.Fatalf("pool conservation %d != %d", total, want)
	}
	r := teamPveTestRole(t, e, 600, "packet-extra")
	r.Set(1061, 44)
	if _, er := e.SystemRedPacket(w, r, nil, "draw", id, 0); !IsRefusal(er) {
		t.Fatal("31st claim")
	}
	r.Set(1061, 45)
	if _, er := e.SystemRedPacket(w, r, nil, "open", id, 0); !IsRefusal(er) {
		t.Fatal("cross server access")
	}
	r.Set(1061, 44)
	e.SystemRedPacketProduce(owner, 1, 101000, 6666)
	pending, _ = e.SystemRedPacketPending(owner)
	id = pending[0].PacketID
	if _, er := e.SystemRedPacket(w, owner, room, "send", id, 1); er != nil {
		t.Fatal(er)
	}
	p, _ := e.systemPacketPlayer(r)
	p.Counts[1] = 10
	writePrivate(r, systemPacketKey, p)
	if _, er := e.SystemRedPacket(w, r, nil, "draw", id, 0); !IsRefusal(er) {
		t.Fatal("daily limit")
	}
}
func TestSystemRedPacketUnionAuthorization(t *testing.T) {
	e := teamPveTestEngine(t)
	w := &storage.Role{Attributes: map[string]any{}}
	owner := teamPveTestRole(t, e, 811, "packet-union-owner")
	member := teamPveTestRole(t, e, 812, "packet-union-member")
	for _, r := range []*storage.Role{owner, member} {
		r.Set(1061, 1)
		r.Set(1052, 77)
	}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{77: {ID: 77, Leader: owner.ID, Members: map[int64]UnionMember{owner.ID: {ID: owner.ID, Account: owner.Account}, member.ID: {ID: member.ID, Account: member.Account}}}}}
	writePrivate(w, "unions", u)
	e.SystemRedPacketProduce(owner, 1, 101000, 6666)
	p, _ := e.SystemRedPacketPending(owner)
	id := p[0].PacketID
	scope, _ := e.ChatScope(owner, "2-")
	room := ChatInitial(scope)
	if _, er := e.SystemRedPacket(w, owner, room, "send", id, 2); er != nil {
		t.Fatal(er)
	}
	if _, er := e.SystemRedPacket(w, member, nil, "open", id, 0); er != nil {
		t.Fatal(er)
	}
	delete(u.Guilds[77].Members, member.ID)
	writePrivate(w, "unions", u)
	if _, er := e.SystemRedPacket(w, member, nil, "draw", id, 0); !IsRefusal(er) {
		t.Fatal("stale union attr authorized ex-member")
	}
	if _, er := e.SystemRedPacket(w, member, nil, "open", id, 0); !IsRefusal(er) {
		t.Fatal("former member detail leaked")
	}
}
