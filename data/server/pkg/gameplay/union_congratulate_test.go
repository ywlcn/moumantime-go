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

func TestUnionCongratulateTransactions(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("congratulate-%d-world", stamp)
	owner := fmt.Sprintf("congratulate-%d-owner", stamp)
	member := fmt.Sprintf("congratulate-%d-member", stamp)
	makeRole := func(id int64, acc string) *storage.Role {
		r := teamPveTestRole(t, e, id, acc)
		r.Set(Key(2004, 116), 1)
		r.Set(Key(13005, 101000), 0)
		return r
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000711, Account: world, Attributes: map[string]any{}}
	}, owner: func() *storage.Role { return makeRole(stamp/1000, owner) }, member: func() *storage.Role { return makeRole(stamp/1000+1, member) }}
	var card any
	var id string
	_, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		w, r, m := rs[world], rs[owner], rs[member]
		u := &UnionRegistry{Guilds: map[int64]*UnionData{77: {ID: 77, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account, Job: 4}, m.ID: {ID: m.ID, Account: m.Account}}}}}
		if er := writePrivate(w, "unions", u); er != nil {
			return er
		}
		if _, _, er := e.UnionCongratulate(w, r, "initiate", 1001, "", nil); !IsRefusal(er) {
			return errors.New("unearned milestone accepted")
		}
		r.Set(Key(1022, 102029), 1)
		out, _, er := e.UnionCongratulate(w, r, "initiate", 1001, "", nil)
		if er != nil {
			return er
		}
		card = out.(map[string]any)["card"]
		id = card.(map[string]any)["congratulateId"].(string)
		if card.(map[string]any)["giantSkin"].(int64) == 0 {
			return errors.New("skin missing")
		}
		if _, _, er = e.UnionCongratulate(w, r, "initiate", 1001, "", nil); !IsRefusal(er) {
			return errors.New("duplicate milestone")
		}
		if _, _, er = e.UnionCongratulate(w, r, "congratulate", 0, id, nil); !IsRefusal(er) {
			return errors.New("self award")
		}
		if _, _, er = e.UnionCongratulate(w, r, "settlement", 0, id, nil); !IsRefusal(er) {
			return errors.New("premature settlement")
		}
		if _, _, er = e.UnionCongratulate(w, r, "initiate", 2001, "", nil); !IsRefusal(er) {
			return errors.New("unearned effect")
		}
		r.Set(Key(27022, e.Config.Get("GiantEffect", 1020882).N("giant")), 1020882)
		if _, _, er = e.UnionCongratulate(w, r, "initiate", 2001, "", nil); er != nil {
			return er
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	query := func(st *storage.Store, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.LimitedReceipt(rs[member], nonce, 1, "congratulate", id, func(r *storage.Role) (any, error) {
				v, _, er := e.UnionCongratulate(rs[world], r, "congratulate", 0, id, nil)
				return v, er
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
	if _, err = query(a, true); err == nil {
		t.Fatal("rollback absent")
	}
	r, _ := b.LoadOrCreate(member, makers[member])
	if Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("rollback award leaked")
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
			if _, er := query(st, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	award, err := query(a, false)
	if err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(member, makers[member])
	if err != nil {
		t.Fatal(err)
	}
	amount := Get(r, Key(13005, 101000))
	if amount < 50 || amount > 80 || Get(r, 2054) != amount {
		t.Fatalf("award inconsistent %d", amount)
	}
	var count, settlement any
	var cards []any
	var got, viewed []string
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		w, r, m := rs[world], rs[owner], rs[member]
		if _, _, er := e.UnionCongratulate(w, m, "congratulate", 0, id, nil); !IsRefusal(er) {
			return errors.New("duplicate different receipt")
		}
		if _, _, er := e.UnionCongratulate(w, m, "markViewed", 0, "", []string{id}); er != nil {
			return er
		}
		var er error
		count, _, er = e.UnionCongratulate(w, m, "participationCount", 0, "", []string{id})
		if er != nil {
			return er
		}
		cards, got, viewed, er = e.UnionCongratulateSnapshot(w, m)
		if er != nil {
			return er
		}
		if len(got) != 1 || len(viewed) != 1 {
			return errors.New("snapshot flags lost")
		}
		now += 1200
		if _, _, er = e.UnionCongratulate(w, m, "settlement", 0, id, nil); !IsRefusal(er) {
			return errors.New("nonowner settlement")
		}
		settlement, _, er = e.UnionCongratulate(w, r, "settlement", 0, id, nil)
		if er != nil {
			return er
		}
		if _, _, er = e.UnionCongratulate(w, r, "settlement", 0, id, nil); !IsRefusal(er) {
			return errors.New("settle duplicate")
		}
		if Get(r, Key(13005, 101000)) != 0 {
			return errors.New("fabricated owner award")
		}
		now += 86400
		if er = e.UnionCongratulateDaily(m); er != nil {
			return er
		}
		if Get(m, 2054) != 0 {
			return errors.New("daily projection stale")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(map[string]any{"card": card, "award": award, "count": count, "settlement": settlement, "cards": cards, "got": got, "viewed": viewed}, "", "  ")
		if err = os.WriteFile(filepath.Join(d, "congratulate-wire.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("dualStore=%v; 12 concurrent identical claims, exact award=%d; rollback, reopen, true milestone/effect condition, cap projection, settlement passed", a != b, amount)
}
func TestUnionCongratulateCapAndMembership(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now, 0) }
	w := &storage.Role{Attributes: map[string]any{}}
	r := teamPveTestRole(t, e, 411, "cap-owner")
	m := teamPveTestRole(t, e, 412, "cap-member")
	for _, v := range []*storage.Role{r, m} {
		v.Set(Key(2004, 116), 1)
	}
	r.Set(Key(1022, 102029), 1)
	u := &UnionRegistry{Guilds: map[int64]*UnionData{77: {ID: 77, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account}, m.ID: {ID: m.ID, Account: m.Account}}}}}
	writePrivate(w, "unions", u)
	out, _, er := e.UnionCongratulate(w, r, "initiate", 1001, "", nil)
	if er != nil {
		t.Fatal(er)
	}
	id := out.(map[string]any)["card"].(map[string]any)["congratulateId"].(string)
	p, _ := e.unionCongratulatePlayer(m)
	p.Granted = 1499
	writePrivate(m, unionCongratulateKey, p)
	before := Get(m, Key(13005, 101000))
	if _, _, er = e.UnionCongratulate(w, m, "congratulate", 0, id, nil); er != nil {
		t.Fatal(er)
	}
	if Get(m, 2054) != 1500 || Get(m, Key(13005, 101000)) != before+1 {
		t.Fatal("cap exceeded")
	}
	r.Set(Key(1022, 102030), 1)
	row := e.Config.Get("UnionCongratulate", 1002)
	_, args := Args(row["need_con"])
	r.Set(Key(1022, gameconfig.Number(args[0])), 1)
	out, _, er = e.UnionCongratulate(w, r, "initiate", 1002, "", nil)
	if er != nil {
		t.Fatal(er)
	}
	id = out.(map[string]any)["card"].(map[string]any)["congratulateId"].(string)
	out, _, er = e.UnionCongratulate(w, m, "congratulate", 0, id, nil)
	if er != nil {
		t.Fatal(er)
	}
	raw, _ := json.Marshal(out)
	var v struct {
		AwardData struct {
			IDs []int64 `json:"ids"`
		} `json:"awardData"`
	}
	json.Unmarshal(raw, &v)
	if len(v.AwardData.IDs) != 0 {
		t.Fatal("cap must return empty award")
	}
	delete(u.Guilds[77].Members, m.ID)
	writePrivate(w, "unions", u)
	if _, _, er = e.UnionCongratulate(w, m, "participationCount", 0, "", []string{id}); !IsRefusal(er) {
		t.Fatal("former member access")
	}
	cards, _, _, _ := e.UnionCongratulateSnapshot(w, m)
	if len(cards) != 0 {
		t.Fatal("former member snapshot")
	}
	now += 86400
	if er = e.UnionCongratulateDaily(m); er != nil || Get(m, 2054) != 0 {
		t.Fatal("daily reset")
	}
}
