package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestUnionHonorSimulationLifecycleDB(t *testing.T) {
	e := unionMetadataEngine(t)
	now := time.Date(2026, 10, 31, 15, 30, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	prefix := fmt.Sprintf("honor-sim-%d", time.Now().UnixNano())
	sharedAccount := "\x00" + prefix
	leader, member, visitor := prefix+"-leader", prefix+"-member", prefix+"-visitor"
	base := time.Now().UnixMicro()
	init := map[string]func() *storage.Role{}
	for i, account := range []string{leader, member, visitor} {
		id := base + int64(i)
		account := account
		init[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 6111), 1)
			r.Set(Key(2004, 6112), 1)
			r.Set(Key(13005, 101000), 1000)
			r.Set(1061, 1)
			return r
		}
	}
	init[sharedAccount] = func() *storage.Role {
		r := &storage.Role{ID: base + 3, Account: sharedAccount, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Name: "test union", Leader: base, Flag: 1, Members: map[int64]UnionMember{base: {ID: base, Account: leader, Job: 1}, base + 1: {ID: base + 1, Account: member, Job: 4}}}}})
		return r
	}
	if _, err := a.TransactionMany(init, func(map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	concurrent := func(f func(map[string]*storage.Role) error, want int) {
		t.Helper()
		var wg sync.WaitGroup
		ch := make(chan error, 12)
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := a
				if i%2 == 1 {
					s = b
				}
				_, err := s.TransactionMany(init, f)
				ch <- err
			}(i)
		}
		wg.Wait()
		close(ch)
		n := 0
		for err := range ch {
			if err == nil {
				n++
			} else if !IsRefusal(err) {
				t.Fatal(err)
			}
		}
		if n != want {
			t.Fatalf("success %d want %d", n, want)
		}
	}
	concurrent(func(rs map[string]*storage.Role) error {
		return e.RecordUnionHonor(rs[sharedAccount], rs, "actual-result-1", 101, 25000, 160002)
	}, 12)
	call := func(account, op string, tid, uid, id, index int64) any {
		t.Helper()
		var out any
		_, err := a.TransactionMany(init, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.UnionHonorAction(rs[sharedAccount], rs[account], op, 1, tid, uid, id, index, nil)
			return err
		})
		if err != nil {
			t.Fatalf("%s %v", op, err)
		}
		return out
	}
	rank := call(leader, "getCurrentMonthRank", 0, 0, 0, 0).(map[string]any)
	if rank["myRank"] != 1 || rank["rank"].([]map[string]any)[0]["honor"] != int64(27000) {
		t.Fatal(rank)
	}
	for _, op := range []string{"getLastMonthRank", "getTotalRank", "getCurrentMonthRankRewards", "getLastMonthRankRewards", "getGroupUnions"} {
		call(leader, op, 0, 0, 0, 0)
	}
	concurrent(func(rs map[string]*storage.Role) error {
		_, err := e.UnionHonorAction(rs[sharedAccount], rs[leader], "kiss", 0, 0, 0, 0, 0, nil)
		return err
	}, 1)
	call(leader, "celebrationEnter", 0, 101, 0, 0)
	concurrent(func(rs map[string]*storage.Role) error {
		_, err := e.UnionHonorAction(rs[sharedAccount], rs[leader], "redEnvelopeBuy", 0, 127010, 0, 0, 0, nil)
		return err
	}, 1)
	list := call(visitor, "redEnvelope", 0, 101, 0, 0).(map[string]any)
	packet := list["redEnvelopeList"].([]*HonorPacket)[0]
	call(visitor, "redEnvelopeGet", 0, 101, packet.ID, 0)
	call(visitor, "redEnvelopeCount", 127010, 101, 0, 0)
	concurrent(func(rs map[string]*storage.Role) error {
		_, err := e.UnionHonorAction(rs[sharedAccount], rs[visitor], "redEnvelopeReceive", 0, 0, 101, packet.ID, 0, nil)
		return err
	}, 1)
	concurrent(func(rs map[string]*storage.Role) error {
		_, err := e.UnionHonorAction(rs[sharedAccount], rs[visitor], "congratulate", 0, 0, 101, 0, 0, nil)
		return err
	}, 1)
	_, err := a.TransactionMany(init, func(rs map[string]*storage.Role) error {
		out, err := e.UnionHonorAction(rs[sharedAccount], rs[visitor], "redEnvelopeFilter", 0, 0, 0, 0, 0, map[int64][]int64{101: {packet.ID}})
		if err != nil {
			return err
		}
		if len(out.(map[string]any)["unionRedEnvelope"].(map[int64][]int64)[101]) != 0 {
			t.Error("claimed packet remained receivable")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("rollback producer after both members awarded")
	_, err = a.TransactionMany(init, func(rs map[string]*storage.Role) error {
		if err := e.RecordUnionHonor(rs[sharedAccount], rs, "rollback-result", 101, 100, 0); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	rank = call(leader, "getLastMonthRank", 0, 0, 0, 0).(map[string]any)
	if rank["claim"] != 1 || rank["myRank"] != 1 {
		t.Fatal(rank)
	}
	concurrent(func(rs map[string]*storage.Role) error {
		_, err := e.UnionHonorAction(rs[sharedAccount], rs[leader], "claimLastMonthRank", 0, 0, 0, 0, 0, nil)
		return err
	}, 1)
	call(member, "claimLastMonthRank", 0, 0, 0, 0)
	now = now.Add(24 * time.Hour)
	settled := call(leader, "celebrationSettlement", 0, 101, 0, 0).(map[string]any)
	if settled["congratulateNum"] != 1 {
		t.Fatal(settled)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(leader, init[leader])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 41051) != 25000 || Get(r, Key(40051, 160002)) != 1 || Get(r, Key(13005, 101000)) != 1000+20-288+150 {
		t.Fatal("producer idempotency/rank payout/rollback invalid", r)
	}
	v, err := c.LoadOrCreate(visitor, init[visitor])
	if err != nil {
		t.Fatal(err)
	}
	if Get(v, Key(13005, 101000)) != 1050 || Get(v, Key(13005, 110124)) != 50 || Get(v, Key(13005, 110021)) != 30 {
		t.Fatal("visitor award duplicated or lost", v)
	}
	shared, err := c.LoadOrCreate(sharedAccount, init[sharedAccount])
	if err != nil {
		t.Fatal(err)
	}
	h, err := e.honorLedger(shared)
	if err != nil {
		t.Fatal(err)
	}
	if h.Previous == nil || !h.Previous.Claims[base] || !h.Previous.Claims[base+1] || h.Events["101:rollback-result"] != "" {
		t.Fatal("archive/rollback lost", h)
	}
}

func TestUnionHonorSwitchUnionFrozenAwardAndOverflow(t *testing.T) {
	e := unionMetadataEngine(t)
	shared, roles, _ := unionMetadataFixture(e)
	actor := roles["union-meta-1"]
	actor.Set(Key(2004, 6111), 1)
	if err := e.RecordUnionHonor(shared, roles, "first", 101, 100, 0); err != nil {
		t.Fatal(err)
	}
	if err := e.RecordUnionHonor(shared, roles, "first", 101, 101, 0); !IsRefusal(err) {
		t.Fatal("identity reused", err)
	}
	u, err := ReadUnions(shared)
	if err != nil {
		t.Fatal(err)
	}
	member := u.Guilds[101].Members[actor.ID]
	delete(u.Guilds[101].Members, actor.ID)
	u.Guilds[102].Members[actor.ID] = member
	if err := writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	if err := e.RecordUnionHonor(shared, roles, "second", 102, 200, 0); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) }
	for i := 0; i < 12; i++ {
		out, err := e.UnionHonorAction(shared, actor, "getLastMonthRank", 0, 0, 0, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		rank := out.(map[string]any)
		if rank["myRank"] != 1 || rank["self"].(map[string]any)["unionId"] != int64(102) {
			t.Fatal("display did not select highest eligible guild", rank)
		}
	}
	out, err := e.UnionHonorAction(shared, actor, "claimLastMonthRank", 0, 0, 0, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.(*Award).Counts[0] != 100 {
		t.Fatal("claim differs from displayed eligibility", out)
	}
	actor.Set(Key(40051, 160002), 9007199254740991)
	if err := e.RecordUnionHonor(shared, roles, "overflow", 102, 1, 160002); !IsRefusal(err) {
		t.Fatal("personal trophy overflow", err)
	}
	actor.Set(Key(40051, 160002), 0)
	h, err := e.honorLedger(shared)
	if err != nil {
		t.Fatal(err)
	}
	h.Guilds[102].TotalHonor = 9007199254740990
	if err := writePrivate(shared, unionHonorLedgerKey, h); err != nil {
		t.Fatal(err)
	}
	if err := e.RecordUnionHonor(shared, roles, "weighted-overflow", 102, 0, 160002); !IsRefusal(err) {
		t.Fatal("weighted ledger overflow", err)
	}
}
