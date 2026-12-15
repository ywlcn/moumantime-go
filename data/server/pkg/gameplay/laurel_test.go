package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestLaurelRealAwardsAtomicReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, er = storage.OpenConfig(file)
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
	prefix := fmt.Sprintf("laurel-%d", time.Now().UnixNano())
	world, actor, peer, foreign := prefix+"-world", prefix+"-actor", prefix+"-peer", prefix+"-foreign"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{Account: world, ID: 9000000000868, Attributes: map[string]any{}}
	}}
	for i, name := range []string{actor, peer, foreign} {
		id, server := base+int64(i), int64(1)
		if name == foreign {
			server = 2
		}
		makers[name] = func() *storage.Role {
			return &storage.Role{Account: name, ID: id, Attributes: map[string]any{"1061": server, "615102004": int64(1), "11035613005": int64(30)}}
		}
	}
	call := func(st *storage.Store, name, op string, args gameconfig.Row, fail bool) (any, *LaurelNotice, []LaurelAudience, error) {
		var out any
		var notice *LaurelNotice
		var audience []LaurelAudience
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, notice, audience, er = e.LaurelCommand(rs[world], rs[name], op, args)
			if er == nil && fail {
				return errors.New("rollback laurel")
			}
			return er
		})
		return out, notice, audience, er
	}
	for _, name := range []string{actor, peer, foreign} {
		if _, _, _, err = call(s, name, "getActivityInfo", gameconfig.Row{}, false); err != nil {
			t.Fatal(err)
		}
	}
	load := func(st *storage.Store, name string) *storage.Role {
		r, er := st.LoadOrCreate(name, makers[name])
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	if _, _, _, err = call(s, actor, "prayer", gameconfig.Row{"ten": true}, true); err == nil {
		t.Fatal("prayer rollback accepted")
	}
	if Get(load(s, actor), Key(13005, 110356)) != 30 {
		t.Fatal("rollback consumed tickets")
	}
	if _, _, _, err = call(s, actor, "prayer", gameconfig.Row{"ten": true}, false); err != nil {
		t.Fatal(err)
	}
	if Get(load(s, actor), Key(13005, 110356)) != 25 {
		t.Fatal("native five-prayer cost not applied")
	}
	if _, _, _, err = call(s, actor, "prayer", gameconfig.Row{"ten": false}, false); !IsRefusal(err) {
		t.Fatal("pending prayer overwritten", err)
	}
	// Resume a partially opened prayer through a separate store handle.
	second := open()
	defer second.Close()
	view, _, _, err := call(second, actor, "getActivityInfo", gameconfig.Row{}, false)
	if err != nil || len(view.(map[string]any)["boxes"].([]LaurelBox)) != 5 {
		t.Fatal("pending boxes lost", err)
	}
	var last *LaurelNotice
	var finalBox int64
	for box := int64(0); box < 5; box++ {
		before := load(s, actor)
		beforeRaw, _ := json.Marshal(before)
		if _, _, _, err = call(s, actor, "openBox", gameconfig.Row{"boxId": box}, true); err == nil {
			t.Fatal("open rollback accepted")
		}
		afterRaw, _ := json.Marshal(load(s, actor))
		if string(beforeRaw) != string(afterRaw) {
			t.Fatal("failed opening mutated actor")
		}
		var wg sync.WaitGroup
		type result struct {
			notice   *LaurelNotice
			audience []LaurelAudience
			err      error
		}
		results := make(chan result, 2)
		for _, store := range []*storage.Store{s, second} {
			wg.Add(1)
			go func(st *storage.Store) {
				defer wg.Done()
				_, n, a, er := call(st, actor, "openBox", gameconfig.Row{"boxId": box}, false)
				results <- result{n, a, er}
			}(store)
		}
		wg.Wait()
		close(results)
		for result := range results {
			if result.err != nil {
				t.Fatal(result.err)
			}
			if result.notice != nil {
				if last != nil {
					t.Fatal("duplicate committed settlement notice")
				}
				last = result.notice
				finalBox = box
				if len(result.audience) != 2 {
					t.Fatal("cross-server audience", result.audience)
				}
				for _, a := range result.audience {
					if a.Account == foreign {
						t.Fatal("foreign server received notice")
					}
				}
			}
		}
		if last != nil {
			break
		}
	}
	if last == nil {
		t.Fatal("two axes did not settle")
	}
	r := load(s, actor)
	state, err := e.laurelState(r)
	if err != nil || !state.Settled || state.Axes != 2 {
		t.Fatal("settlement state", err)
	}
	count := state.Count * 5
	if Get(r, Key(13005, 110356+state.Quality)) != count || Get(r, Key(13005, 110355)) != count*state.Quality {
		t.Fatal("notice did not match real inventory")
	}
	if state.Total != 5 || state.Daily != 5 || state.Coins != count*state.Quality {
		t.Fatal("persistent real counters", state)
	}
	award := last.Data["rewards"].(*Award)
	if len(award.IDs) != 2 || last.Data["osmanthusCount"] != state.Count {
		t.Fatal("native notice shape", last.Data)
	}
	beforeCoins := Get(r, Key(13005, 110355))
	if _, n, _, er := call(s, actor, "openBox", gameconfig.Row{"boxId": finalBox}, false); er != nil || n != nil {
		t.Fatal("open replay emitted notice", er, n)
	}
	if Get(load(s, actor), Key(13005, 110355)) != beforeCoins {
		t.Fatal("open replay granted again")
	}
	push := &LaurelNoticePush{Engine: e, World: world, Account: peer, Audience: base + 1, Notice: *last}
	if code, _, er := push.Refresh(load(s, world)); er != nil || code != 2501004 {
		t.Fatal("peer notice refresh", code, er)
	}
	push.Audience++
	if code, _, _ := push.Refresh(load(s, world)); code != 0 {
		t.Fatal("identity mismatch received notice")
	}
	push.Audience--
	s.Close()
	second.Close()
	reopened := open()
	defer reopened.Close()
	view, _, _, err = call(reopened, actor, "getActivityInfo", gameconfig.Row{}, false)
	if err != nil || len(view.(map[string]any)["boxes"].([]LaurelBox)) != 0 {
		t.Fatal("settled prayer reappeared", err)
	}
	report, _, _, err := call(reopened, peer, "getPrizeReports", gameconfig.Row{"count": 100}, false)
	if err != nil || len(report.(map[string]any)["records"].([]any)) != 1 {
		t.Fatal("actual record lost", err)
	}
	if Get(load(reopened, actor), Key(13005, 110355)) != beforeCoins {
		t.Fatal("inventory lost on reopen")
	}
	now = now.Add(7 * 24 * time.Hour)
	if code, _, _ := push.Refresh(load(reopened, world)); code != 0 {
		t.Fatal("cross-period stale notice")
	}
}

func TestLaurelInsufficientAndConfig(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Account: "laurel-no-ticket", ID: 1, Attributes: map[string]any{"1061": int64(1), "615102004": int64(1)}}
	w := &storage.Role{Account: "world", ID: 2, Attributes: map[string]any{}}
	if _, n, _, er := e.LaurelCommand(w, r, "prayer", gameconfig.Row{"ten": false}); !IsRefusal(er) || n != nil {
		t.Fatal("insufficient ticket produced notice", er)
	}
	if len(r.Data) != 0 || len(w.Data) != 0 {
		t.Fatal("failed prayer wrote state")
	}
	definition := LaurelDefinition()
	detail := map[string]any{"detailConfig": map[string]any{"commonConfig": map[string]any{"conditionConfig": []any{}, "mallConfig": []any{}}}}
	DecorateLaurelDetail(definition, detail)
	unique := detail["detailConfig"].(map[string]any)["uniqueConfig"].(string)
	var parsed map[string][]map[string]any
	if json.Unmarshal([]byte(unique), &parsed) != nil || len(parsed["rewardConfig"]) != 5 {
		t.Fatal("quality preview missing")
	}
	for quality := int64(1); quality <= 5; quality++ {
		if cfg.Get("Item", 110356+quality) == nil {
			t.Fatal("invented reward item")
		}
	}
}
