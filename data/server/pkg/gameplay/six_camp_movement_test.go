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

func TestSixCampMarchActualTroopsConcurrentRollbackArrivalReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	acc := fmt.Sprintf("six-camp-movement-%d", time.Now().UnixNano())
	world := acc + "-world"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{Account: acc, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}}}}}); er != nil {
			return er
		}
		_, er := e.SixCampBase(rs[world], r, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, op string, args gameconfig.Row, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampMilitary(rs[world], rs[acc], op, args)
			if er == nil && abort {
				return errors.New("abort")
			}
			return er
		})
		return er
	}
	args := gameconfig.Row{"activityId": 812}
	summon := gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(10)}}}
	if er := call(a, "syncPower", args, false); er != nil {
		t.Fatal(er)
	}
	if er := call(a, "syncPower", args, false); !IsRefusal(er) {
		t.Fatal("cooldown missing", er)
	}
	if er := call(a, "summon", summon, false); !IsRefusal(er) {
		t.Fatal("zero initial reserves accepted", er)
	}
	now = now.Add(10 * time.Minute)
	if er := call(a, "summon", summon, true); er == nil {
		t.Fatal("forced rollback missing")
	}
	r, err := b.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(19147, 1)) != 0 {
		t.Fatal("rolled back troop leaked", err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := call(s, "summon", summon, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("reserve double spend", wins.Load())
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(19147, 1)) != 10 || Get(r, 21147) != 0 || Get(r, Key(23147, 1)) != 100 {
		t.Fatal("military persistence", err)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_MILITARY_FIXTURE"); p != "" {
		dt, er := r.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"attributes": dt, "summon": summon}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	first, er := e.SixCampFirstSync(r)
	if er != nil || first {
		t.Fatal("repeat first-sync popup", er)
	}
	home := Get(r, Key(44147, 1))
	var target int64
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") == 1 && Get(r, Key(38147, tile.N("tid"))) == Get(r, 26147) && sixCampNear(cfg.Get("SixCampTile", home), tile) {
			target = tile.N("tid")
			break
		}
	}
	if target == 0 {
		t.Fatal("real home neighbor missing")
	}
	moveArgs := gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": []any{home, target}, "homePathList": []any{home, target}}
	moveCall := func(store *storage.Store, op string, args gameconfig.Row, abort bool) (any, error) {
		var out any
		_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.SixCampMove(rs[world], rs[acc], op, args)
			if er == nil && abort {
				return errors.New("abort movement")
			}
			return er
		})
		return out, er
	}
	if _, er := moveCall(a, "move", moveArgs, true); er == nil {
		t.Fatal("move rollback missing")
	}
	rolled, er := b.LoadOrCreate(acc, makers[acc])
	if er != nil || Get(rolled, Key(37147, 1)) != 0 {
		t.Fatal("rolled move leaked", er)
	}
	var moveWins atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := moveCall(s, "move", moveArgs, false)
			if er == nil {
				moveWins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if moveWins.Load() != 1 {
		t.Fatal("concurrent duplicate march", moveWins.Load())
	}
	worldRole, er := c.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	ledger, er := e.sixCampMarches(worldRole)
	if er != nil {
		t.Fatal(er)
	}
	moving := ledger.Rows[sixCampMarchKey(2001, 1)].Info
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[acc].Set(Key(13005, 101000), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, er := moveCall(a, "speedUp", gameconfig.Row{"activityId": 812, "soldierType": 1}, true); er == nil {
		t.Fatal("speedup rollback missing")
	}
	funds, er := b.LoadOrCreate(acc, makers[acc])
	if er != nil || Get(funds, Key(13005, 101000)) != 1 {
		t.Fatal("speedup rollback lost currency", er)
	}
	var speedWins atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := moveCall(s, "speedUp", gameconfig.Row{"activityId": 812, "soldierType": 1}, false)
			if er == nil {
				speedWins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if speedWins.Load() != 1 {
		t.Fatal("speedup double spend", speedWins.Load())
	}
	now = now.Add(time.Minute)
	var entry any
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampBase(rs[world], rs[acc], "ping", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
			return er
		}
		var er error
		entry, er = e.SixCampBase(rs[world], rs[acc], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	arrived, er := c.LoadOrCreate(acc, makers[acc])
	if er != nil || Get(arrived, Key(44147, 1)) != target || Get(arrived, Key(37147, 1)) != 0 || Get(arrived, Key(19147, 1)) != 10 {
		t.Fatal("arrival lost troops or location", er)
	}
	worldRole, er = c.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	notice := &SixCampMarchPush{World: world, Period: ledger.Rows[sixCampMarchKey(2001, 1)].Period, ViewerID: 2001, PlayerID: 2001, Kind: 1}
	opcode, latest, er := notice.Refresh(worldRole)
	if er != nil || opcode != 10230002 || latest.(map[string]any)["changeSoldierList"].([]any)[0].(SixCampPathInfo).ArriveMs != 0 {
		t.Fatal("stale movement push survived", er)
	}
	if entry.(map[string]any)["firstSync"] != false || len(entry.(map[string]any)["myTeamList"].([]any)) != 1 {
		t.Fatal("reentry missing actual team", entry)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_MOVEMENT_FIXTURE"); p != "" {
		dt, er := arrived.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"moving": moving, "arrival": latest, "enter": entry, "attributes": dt, "home": home, "target": target}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") == 1 && tile.N("ignore_pathFinding") != 0 {
			arrived.Set(Key(38147, tile.N("tid")), 0)
			if _, er := e.sixCampCheckPath(arrived, []any{tile.N("tid")}); !IsRefusal(er) {
				t.Fatal("ignored pathfinding hostile destination accepted", er)
			}
		}
	}
	// Both an existing march row and a never-marched fallback must survive a
	// same-group union change without keeping the old camp or losing soldiers.
	for _, unionID := range []int64{3002, 3003} {
		_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			u, er := ReadUnions(rs[world])
			if er != nil {
				return er
			}
			for _, guild := range u.Guilds {
				delete(guild.Members, 2001)
			}
			u.Guilds[unionID] = &UnionData{ID: unionID, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}}}
			if er = writePrivate(rs[world], "unions", u); er != nil {
				return er
			}
			entry, er = e.SixCampBase(rs[world], rs[acc], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
			return er
		})
		if err != nil {
			t.Fatal(err)
		}
		switched, er := b.LoadOrCreate(acc, makers[acc])
		if er != nil {
			t.Fatal(er)
		}
		camp := Get(switched, 26147)
		if camp != unionID-3000 || Get(switched, Key(19147, 1)) != 10 || Get(switched, Key(37147, 1)) != 0 || cfg.Get("SixCampTile", Get(switched, Key(44147, 1))).N("city") != cfg.Get("SixCampType", camp).N("city") || len(entry.(map[string]any)["myTeamList"].([]any)) != 1 {
			t.Fatal("same-group union change lost troops/team or retained old home", camp, entry)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := call(c, "summon", summon, false); !IsRefusal(er) {
		t.Fatal("old period entry accepted", er)
	}
}
