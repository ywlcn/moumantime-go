package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampVariantActualProduction(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	wire := map[string]any{}
	for _, id := range []int64{859, 860, 861} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			now := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
			e := &Engine{Config: cfg, Now: func() time.Time { return now }}
			e.Identity, err = serveridentity.New(7, 23, []int64{7, 41})
			if err != nil {
				t.Fatal(err)
			}
			start, _, _ := e.activityPeriod()
			now = time.Unix(start+6*3600, 0)
			if id == 860 {
				now = time.Unix(start+7*3600, 0)
			}
			stamp := time.Now().UnixNano()
			rid := stamp / 1000
			gid := rid + 1
			actor := &storage.Role{ID: rid, Account: fmt.Sprintf("six-variant-%d-%d-actor", stamp, id), Attributes: map[string]any{}}
			shared := &storage.Role{ID: rid + 2, Account: fmt.Sprintf("six-variant-%d-%d-world", stamp, id), Attributes: map[string]any{}}
			profile, _ := SixCampVariant(id)
			record := map[string]any{}
			wire[fmt.Sprint(id)] = record
			base := gameconfig.Row{"activityId": id, "floorId": int64(10000), "groupId": int64(1)}
			if _, er := e.SixCampVariantCommand(shared, actor, "enter", base); !IsRefusal(er) {
				t.Fatal("locked allowed", er)
			}
			// Prepared ownership/power is an explicit unit fixture, not natural progression.
			actor.Set(Key(2004, profile.Module), true)
			actor.Set(5001, 4)
			actor.Set(Key(2021, 1), 101)
			actor.Set(Key(55099, 1), int64(4000000))
			actor.Set(Key(13005, 110193), 20000)
			u := &UnionRegistry{Guilds: map[int64]*UnionData{gid: {ID: gid, ServerID: 41, Name: "variant", Leader: rid, Members: map[int64]UnionMember{rid: {ID: rid, Account: actor.Account}}}}}
			if er := writePrivate(shared, "unions", u); er != nil {
				t.Fatal(er)
			}
			fixtureDir := t.TempDir()
			var production *storage.Store
			if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
				production, err = storage.OpenConfig(file)
			} else {
				production, err = storage.New(fixtureDir)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer production.Close()
			makers := map[string]func() *storage.Role{actor.Account: func() *storage.Role { return actor }, shared.Account: func() *storage.Role { return shared }}
			for account, maker := range makers {
				if _, er := production.LoadOrCreate(account, maker); er != nil {
					t.Fatal(er)
				}
			}
			call := func(op string, args gameconfig.Row) any {
				t.Helper()
				args["activityId"] = id
				var out any
				var er error
				if op == "getBorrowReward" || op == "getFlyReward" || op == "guanDuBackHome" {
					out, er = variantClaimStores(t, e, shared, actor, id, op, args, fixtureDir, production)
				} else {
					if op == "useCavalryItem" {
						before := Get(actor, Key(13005, 110193))
						abort := errors.New("variant producer rollback")
						_, er := production.TransactionMany(makers, func(rs map[string]*storage.Role) error {
							if _, er := e.SixCampVariantCommand(rs[shared.Account], rs[actor.Account], op, args); er != nil {
								return er
							}
							return abort
						})
						if !errors.Is(er, abort) {
							t.Fatal(er)
						}
						check, er := production.LoadOrCreate(actor.Account, makers[actor.Account])
						if er != nil || Get(check, Key(13005, 110193)) != before {
							t.Fatal("producer cost rollback failed", er)
						}
					}
					var roles map[string]*storage.Role
					roles, er = production.TransactionMany(makers, func(rs map[string]*storage.Role) error {
						var er error
						out, er = e.SixCampVariantCommand(rs[shared.Account], rs[actor.Account], op, args)
						return er
					})
					if er == nil {
						*actor = *roles[actor.Account]
						*shared = *roles[shared.Account]
					}
				}
				if er != nil {
					t.Fatalf("%s: %v", op, er)
				}
				record[op] = out
				return out
			}
			detail, er := e.SixCampVariantDetail(actor, id)
			if er != nil {
				t.Fatal(er)
			}
			record["detail"] = detail
			record["main"] = e.SixCampVariantMain(id)
			call("enter", base)
			group := call("getGroupList", base).(map[string]any)
			if group["groupInfoList"].([]any)[0].(map[string]any)["serverId"] != int64(41) {
				t.Fatal("variant lost persisted union origin", group)
			}
			call("syncPower", gameconfig.Row{})
			call("useCavalryItem", gameconfig.Row{"useCount": int64(20000)})
			call("summon", gameconfig.Row{"summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(2000)}}})
			v, _, er := e.sixCampVariantWorld(shared, profile)
			if er != nil {
				t.Fatal(er)
			}
			st := v.Players[rid]
			origin := st.Troops[1].Tile
			target := int64(0)
			for _, r := range cfg.Tables["SixCampTile"] {
				wanted := (id == 859 && r.N("type") == 12) || (id == 860 && r.N("city") == 207) || (id == 861 && r.N("type") == 20)
				if r.N("mapType") == profile.Map && wanted {
					target = r.N("tid")
					break
				}
			}
			if target == 0 {
				t.Fatal("static target missing")
			}
			conquer := func(target, origin int64) {
				// Find a real contiguous route, then conquer each tile with paid troops.
				prev := map[int64]int64{origin: 0}
				queue := []int64{origin}
				for len(queue) > 0 && prev[target] == 0 {
					a := queue[0]
					queue = queue[1:]
					for _, b := range cfg.Tables["SixCampTile"] {
						bid := b.N("tid")
						if b.N("mapType") != profile.Map {
							continue
						}
						if _, seen := prev[bid]; seen {
							continue
						}
						if sixCampNear(cfg.Get("SixCampTile", a), b) {
							prev[bid] = a
							queue = append(queue, bid)
						}
					}
				}
				if _, ok := prev[target]; !ok {
					t.Fatal("no static path")
				}
				path := []int64{target}
				for path[len(path)-1] != origin {
					path = append(path, prev[path[len(path)-1]])
				}
				for l, r := 0, len(path)-1; l < r; l, r = l+1, r-1 {
					path[l], path[r] = path[r], path[l]
				}
				for i := 1; i < len(path); i++ {
					v, _, _ = e.sixCampVariantWorld(shared, profile)
					need := int64(2000) - v.Players[rid].Troops[1].Count
					if need > 0 {
						call("summon", gameconfig.Row{"summonList": []any{map[string]any{"soldierType": int64(1), "count": need}}})
					}
					call("move", gameconfig.Row{"soldierType": int64(1), "pathList": []any{path[i-1], path[i]}, "homePathList": []any{}})
					now = now.Add(31 * time.Second)
					call("ping", base)
				}
				v, _, _ = e.sixCampVariantWorld(shared, profile)
				st = v.Players[rid]
				g := v.Groups[1]
				canonical, _ := e.sixCampVariantCanonical(profile, target)
				if g.Tiles[canonical].Camp != st.Camp {
					t.Fatal("real conquest absent")
				}

			}
			conquer(target, origin)
			if id == 859 {
				for _, row := range cfg.Tables["SixCampTile"] {
					if row.N("mapType") == 3 && row.N("type") == 16 {
						v, _, _ = e.sixCampVariantWorld(shared, profile)
						conquer(row.N("tid"), v.Players[rid].Troops[1].Tile)
						break
					}
				}
			}
			if id == 859 {
				now = time.Unix(start+10*3600, 0)
				call("getBorrowInfo", base)
				out := call("getBorrowReward", base).(map[string]any)
				if out["value"].(int64) <= 0 || out["awardData"].(*Award).Counts[0] != 10 {
					t.Fatal(out)
				}
				if _, er = e.SixCampVariantCommand(shared, actor, "getBorrowReward", base); !IsRefusal(er) {
					t.Fatal("repeat borrow", er)
				}
			}
			if id == 860 {
				now = time.Unix(start+12*3600, 0)
				a := call("getFlyReward", base).(*Award)
				if len(a.Counts) != 1 || a.Counts[0] != 10 {
					t.Fatal(a)
				}
				if _, er = e.SixCampVariantCommand(shared, actor, "getFlyReward", base); !IsRefusal(er) {
					t.Fatal("repeat fly", er)
				}
			}
			if id == 861 {
				call("guanDuBackHome", gameconfig.Row{"backHomeList": []any{map[string]any{"soldierType": int64(1), "count": int64(1)}}})
				if Get(actor, Key(13005, 139002)) != 10 {
					t.Fatal("pursuit reward missing")
				}
			}
			if id == 859 {
				now = time.Unix(start+18*3600, 0)
				ranks := call("getSacrificeRank", base).(map[string]any)["rankList"].([]any)
				if len(ranks) == 0 || gameconfig.Row(ranks[0].(map[string]any)).N("value") < 1 {
					t.Fatal("actual altar ownership not frozen", ranks)
				}
				view, er := e.SixCampVariantAttributes(actor, id)
				if er != nil {
					t.Fatal(er)
				}
				level := int64(0)
				for i := 0; i < len(view); i += 2 {
					if fmt.Sprint(view[i]) == "52147" {
						level = gameconfig.Number(view[i+1])
					}
				}
				if level < 1 {
					t.Fatal("altar level absent from native DT")
				}
			}
			if Get(actor, 21147) != 0 || Get(actor, 26147) != 0 {
				t.Fatal("ordinary six camp state contaminated")
			}
		})
	}
	if file := os.Getenv("SIX_VARIANT_WIRE"); file != "" {
		raw, er := json.Marshal(wire)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
