package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnionShareGiftCandidateConcurrentMembershipAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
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
	stamp := time.Now().UnixNano()
	baseID := stamp%1000000000000 + 1000000
	prefix := fmt.Sprintf("gift-candidate-%d", stamp)
	world := prefix + "-world"
	actor := prefix + "-actor"
	late := prefix + "-late"
	unionID := int64(81001)
	initial := func(acc string) *storage.Role {
		r := &storage.Role{Account: acc, ID: baseID, Attributes: map[string]any{}}
		if acc == world {
			r.ID = baseID + 1
		}
		if acc == late {
			r.ID = baseID + 2
		}
		r.Set(Key(2004, 5006), true)
		r.Set(Key(2004, 5077), true)
		return r
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return initial(world) }, actor: func() *storage.Role { return initial(actor) }, late: func() *storage.Role { return initial(late) }}
	var id int64
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		w, r := rs[world], rs[actor]
		u := &UnionRegistry{Guilds: map[int64]*UnionData{unionID: {ID: unionID, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: actor}}}}}
		if er := writePrivate(w, "unions", u); er != nil {
			return er
		}
		if _, er := e.PublishUnionMassGift(w, 1); !IsRefusal(er) {
			return fmt.Errorf("missing upstream settlement accepted: %v", er)
		}
		// Explicit isolated fixture of the NOT-YET-IMPLEMENTED mass journal producer.
		// This test verifies downstream persistence only, never actual combat.
		journal := map[int64]*WarMassSettlement{1: {ID: 1, UnionID: unionID, SenderID: r.ID, EventTid: 1, CompletedMS: now.UnixMilli(), Win: true, Report: "fixture-only-not-combat-proof", Members: map[int64]bool{r.ID: true}}}
		if er := writePrivate(w, "war:mass-settlements", journal); er != nil {
			return er
		}
		var er error
		id, er = e.PublishUnionMassGift(w, 1)
		if er != nil {
			return er
		}
		again, er := e.PublishUnionMassGift(w, 1)
		if er != nil || again != id {
			return fmt.Errorf("publish replay %d %v", again, er)
		}
		u.Guilds[unionID].Members[rs[late].ID] = UnionMember{ID: rs[late].ID, Account: late}
		return writePrivate(w, "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, who, op string) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.UnionShareGift(rs[world], rs[who], op, unionID, id)
			return er
		})
		return out, er
	}
	login, err := call(a, actor, "login")
	if err != nil {
		t.Fatal(err)
	}
	before, err := call(a, actor, "get")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, late, "receive"); !IsRefusal(err) {
		t.Fatal("late member eligible", err)
	}
	// Abort after both the actual currency and receipt were changed. Neither
	// change may escape TransactionMany, including through a second SQL handle.
	abort := errors.New("isolated union gift rollback probe")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.UnionShareGift(rs[world], rs[actor], "receive", unionID, id); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal("rollback probe did not abort", err)
	}
	rollbackRole, err := b.LoadOrCreate(actor, makers[actor])
	if err != nil || Get(rollbackRole, Key(13005, 101000)) != 0 {
		t.Fatal("aborted award persisted", err)
	}
	rollbackDetail, err := call(b, actor, "get")
	if err != nil {
		t.Fatal(err)
	}
	if len(rollbackDetail.(map[string]any)["detail"].(map[string]any)["receiveList"].([]UnionShareReceipt)) != 0 {
		t.Fatal("aborted receipt persisted")
	}
	var wg sync.WaitGroup
	var success atomic.Int64
	var result any
	var mu sync.Mutex
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			out, er := call(s, actor, "receive")
			if er == nil {
				success.Add(1)
				mu.Lock()
				result = out
				mu.Unlock()
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatal("claim count", success.Load())
	}
	c := open()
	defer c.Close()
	if _, err = call(c, actor, "receive"); !IsRefusal(err) {
		t.Fatal("reopened replay", err)
	}
	saved, err := c.LoadOrCreate(actor, func() *storage.Role { return initial(actor) })
	if err != nil || Get(saved, Key(13005, 101000)) != 10 {
		t.Fatal("actual persisted currency", err)
	}
	after, err := call(c, actor, "get")
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("SHIGUANG_UNION_SHARE_GIFT_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"login": login, "before": before, "receive": result, "after": after}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(12 * time.Hour)
	empty, err := call(c, actor, "login")
	if err != nil || len(empty.(map[string]any)["giftList"].([]any)) != 0 {
		t.Fatal("expiry", err)
	}
	if _, err = call(c, actor, "get"); err != nil {
		t.Fatal("history lost", err)
	}
}
