package progression

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWarRecordsRegisteredActualBattle(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct{ Early, Late, EarlyCount, LateCount int64 }
	expected := map[bool]*outcome{}
	for _, mode := range []string{"early-first", "late-first", "offline", "weak-early-first", "weak-late-first", "weak-offline", "tie-late-first", "tie-offline"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
			weak := strings.HasPrefix(mode, "weak-")
			start := now.Unix()
			e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
			var store *storage.Store
			if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
				store, err = storage.OpenConfig(p)
			} else {
				store, err = storage.New(t.TempDir())
			}
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			prefix := fmt.Sprintf("siege-order-%d", time.Now().UnixNano())
			world := prefix + "-world"
			makers := map[string]func() *storage.Role{world: func() *storage.Role { return user.Initial(world) }}
			accounts := []string{}
			for i := 0; i < 5; i++ {
				acc := fmt.Sprintf("%s-%d", prefix, i)
				accounts = append(accounts, acc)
				makers[acc] = func() *storage.Role { return user.Initial(acc) }
			}
			_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 3, Members: map[int64]gameplay.UnionMember{}}}}
				for i, acc := range accounts {
					r := rs[acc]
					u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc}
					r.Set(1052, 1)
					r.Set(3061, start-2*86400)
					r.Set(gameplay.Key(2004, 5006), true)
					if er := e.WarFoundationSync(r); er != nil {
						return er
					}
					if i > 1 {
						continue
					}
					// Explicit persistent battle fixture: both teams have overwhelming power,
					// so this test isolates the event scheduler, not soldier-source arithmetic.
					r.Set(gameplay.Key(90041, 1), 50000)
					r.Set(gameplay.Key(89041, 1), 1)
					offset := int64(i * 3)
					if strings.HasPrefix(mode, "tie-") {
						offset = 0
					}
					attacks := map[int64]*gameplay.WarAssault{1: {ID: int64(i + 1), Kind: 1, UnionID: 1, City: 1002, Round: gameplay.Get(r, 63041), Start: start + offset, End: start + 14 + offset, Path: []int64{1001, 1002}, Stats: gameplay.WarSoldierStats{Soldier: 101, Count: 50000, Power: 1000000000000}}}
					if weak {
						attacks[1].Stats.Power = 1
					}
					raw, _ := json.Marshal(attacks)
					if r.Data == nil {
						r.Data = map[string]json.RawMessage{}
					}
					r.Data["war:assault"] = raw
				}
				raw, _ := json.Marshal(u)
				rs[world].Data = map[string]json.RawMessage{"unions": raw}
				territory := gameplay.WarTerritory{Next: 2, Cities: map[int64]*gameplay.WarCityBattle{1002: {City: 1002, Round: gameplay.Get(rs[accounts[0]], 63041), NPC: map[int64]int64{95: 3}}}}
				raw, _ = json.Marshal(territory)
				rs[world].Data["war:territory"] = raw
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			now = time.Unix(start+14, 0)
			sentinel := errors.New("rollback battle records")
			_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				if err := e.WarAssaultSettle(rs[world], rs[accounts[0]], rs); err != nil {
					return err
				}
				return sentinel
			})
			if !errors.Is(er, sentinel) {
				t.Fatal(er)
			}
			checkRole, _ := store.LoadOrCreate(accounts[0], makers[accounts[0]])
			if len(checkRole.Data["war:records"]) != 0 {
				t.Fatal("failed transaction persisted record")
			}
			now = time.Unix(start, 0)
			ticks := []int64{14, 17, 20, 21, 24, 60}
			if strings.HasSuffix(mode, "offline") {
				ticks = []int64{20, 60}
			}
			for _, tick := range ticks {
				now = time.Unix(start+tick, 0)
				order := []int{0, 1}
				if strings.HasSuffix(mode, "late-first") {
					order = []int{1, 0}
				}
				for _, i := range order {
					_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
						if er := e.WarAssaultSettle(rs[world], rs[accounts[i]], rs); er != nil {
							return er
						}
						for _, acc := range accounts {
							if er := e.WarMovementSync(rs[acc]); er != nil {
								return er
							}
						}
						return nil
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				if weak && tick == 20 {
					for i, acc := range accounts[:2] {
						r, _ := store.LoadOrCreate(acc, makers[acc])
						var moves map[int64]*gameplay.WarMovement
						_ = json.Unmarshal(r.Data["war:movement"], &moves)
						m := moves[1]
						if m == nil || m.State != 2 || m.Begin != start+14+int64(i*3) || m.End != start+21+int64(i*3) || m.Start != 1002 || m.Target != 1001 {
							t.Fatalf("event-time return differs: %+v", m)
						}
					}
				}
			}
			reg := message.NewRegistry()
			m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
			m.registerWarHistory(reg, world)
			m.registerWarRecord(reg, world)
			actorRole, er := store.LoadOrCreate(accounts[0], makers[accounts[0]])
			if er != nil {
				t.Fatal(er)
			}
			query := func(reg *message.Registry, tid int64) message.Result {
				out, er := reg.Dispatch(&message.Session{Account: accounts[0], RoleID: actorRole.ID, Authenticated: true}, proto.Request{Sequence: 8, Module: "war", Operation: "getCityFirstOccupyInfo", Data: map[string]any{"tid": tid}})
				if er != nil {
					t.Error(er)
				}
				return out
			}
			recordQuery := func(rr *message.Registry) message.Result {
				v, er := rr.Dispatch(&message.Session{Account: accounts[0], RoleID: actorRole.ID, Authenticated: true}, proto.Request{Sequence: 12, Module: "war", Operation: "getRecord"})
				if er != nil {
					t.Error(er)
				}
				return v
			}
			records := recordQuery(reg)
			if records.Response.Code != nil {
				t.Fatal(records.Response)
			}
			recData := records.Response.Data.(map[string]any)
			self := recData["selfRecordL"].([]gameplay.WarPersonalRecord)
			cities := recData["cityRecordL"].([]gameplay.WarCityRecord)
			wantCount := 2
			if weak {
				wantCount = 1
			}
			if len(self) != wantCount {
				t.Fatalf("actual fight count %d want %d", len(self), wantCount)
			}
			for _, v := range self {
				if v.Win == weak || v.Team.Total != v.Team.Left+v.Team.Die || v.Team.Die <= 0 || v.Team.Tid == 0 || v.Attack.FightInfo.OtherTeam.Total <= 0 || v.Attack.Tid != 1002 {
					t.Fatalf("bad real report %+v", v)
				}
			}
			if weak {
				if len(cities) != 0 {
					t.Fatal("failed battle created city win")
				}
			} else {
				if len(cities) != 1 || len(cities[0].Ranks) != 2 || cities[0].Ranks[0].Score != 2 || cities[0].Ranks[0].Die <= 0 || cities[0].Ranks[0].Kill <= 0 {
					t.Fatalf("bad actual city record %+v", cities)
				}
			}
			if p := os.Getenv("WAR_RECORD_FIXTURE"); p != "" && !weak {
				wire, _ := msgpack.Marshal(records.Response)
				raw, _ := json.Marshal(map[string]string{"records": base64.StdEncoding.EncodeToString(wire)})
				if er := os.WriteFile(p, raw, 0600); er != nil {
					t.Fatal(er)
				}
			}
			out := query(reg, 1002)
			if out.Response.Code != nil {
				t.Fatalf("query %+v", out.Response)
			}
			info := out.Response.Data.(map[string]any)
			ranks := info["ranks"].([]gameplay.WarFirstOccupyRank)
			if weak {
				if info["unionId"].(int64) != 0 || len(ranks) != 0 {
					t.Fatal("false first capture")
				}
			} else {
				if info["unionId"].(int64) != 1 || len(ranks) != 2 || ranks[0].RoleID != actorRole.ID || ranks[0].Score != 2 || ranks[1].Score != 1 {
					t.Fatalf("wrong real rank: %+v", info)
				}
			}
			if query(reg, 2001).Response.Code == nil || query(reg, 0).Response.Code == nil {
				t.Fatal("invalid map/city accepted")
			}
			other := store
			if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
				other, er = storage.OpenConfig(path)
				if er != nil {
					t.Fatal(er)
				}
				defer other.Close()
			}
			reg2 := message.NewRegistry()
			m2 := &Module{Context: &message.Context{Store: other, Engine: e, Initialize: user.Initial}}
			m2.registerWarHistory(reg2, world)
			m2.registerWarRecord(reg2, world)
			var wg sync.WaitGroup
			for n := 0; n < 12; n++ {
				wg.Add(1)
				go func(n int) {
					defer wg.Done()
					rr := reg
					if n%2 != 0 {
						rr = reg2
					}
					v := recordQuery(rr)
					if v.Response.Code != nil {
						t.Error("concurrent query rejected")
					}
				}(n)
			}
			wg.Wait()
			if path := os.Getenv("WAR_FIRST_OCCUPY_FIXTURE"); path != "" && !weak {
				wire, er := msgpack.Marshal(out.Response)
				if er != nil {
					t.Fatal(er)
				}
				raw, _ := json.Marshal(map[string]string{"occupied": base64.StdEncoding.EncodeToString(wire)})
				if er = os.WriteFile(path, raw, 0600); er != nil {
					t.Fatal(er)
				}
			}
			if !weak {
				_, er = store.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarRecordCityOwnership(rs[world], 1002, 2) })
				if er != nil {
					t.Fatal(er)
				}
				later := query(reg, 1002).Response.Data.(map[string]any)
				if later["unionId"].(int64) != 1 {
					t.Fatal("first owner changed with current owner")
				}
			}
			got := outcome{}
			for i := 0; i < 2; i++ {
				r, er := store.LoadOrCreate(accounts[i], makers[accounts[i]])
				if er != nil {
					t.Fatal(er)
				}
				var attacks map[int64]*gameplay.WarAssault
				if er = json.Unmarshal(r.Data["war:assault"], &attacks); er != nil {
					t.Fatal(er)
				}
				a := attacks[1]
				if !a.Finished || a.Won == weak {
					t.Fatalf("unfinished team: %+v", a)
				}
				if i == 0 {
					got.Early = a.Kills
					got.EarlyCount = gameplay.Get(r, gameplay.Key(90041, 1))
				} else {
					got.Late = a.Kills
					got.LateCount = gameplay.Get(r, gameplay.Key(90041, 1))
				}
			}
			if weak {
				for _, acc := range accounts[:2] {
					r, _ := store.LoadOrCreate(acc, makers[acc])
					var move map[int64]*gameplay.WarMovement
					_ = json.Unmarshal(r.Data["war:movement"], &move)
					if move[1] == nil || move[1].State != 0 || move[1].End != 0 || move[1].Target != 1001 {
						t.Fatalf("offline failure return differs: %+v", move[1])
					}
				}
				if got.EarlyCount != 45000 || got.LateCount != 45000 {
					t.Fatalf("loss %+v", got)
				}
			}
			if !weak && (got.Early != 2 || got.Late != 1) {
				t.Fatalf("event priority lost: %+v", got)
			}
			if expected[weak] == nil {
				expected[weak] = &got
			} else if got != *expected[weak] {
				t.Fatalf("polling changes outcome: got %+v want %+v", got, *expected[weak])
			}
			if mode == "early-first" {
				now = now.Add(time.Second)
				_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if er := e.WarRecordCityOwnership(rs[world], 1002, 0); er != nil {
						return er
					}
					var worldState gameplay.WarTerritory
					json.Unmarshal(rs[world].Data["war:territory"], &worldState)
					worldState.Cities[1002].NPC = map[int64]int64{95: 1}
					raw, _ := json.Marshal(worldState)
					rs[world].Data["war:territory"] = raw
					r := rs[accounts[0]]
					r.Set(gameplay.Key(90041, 1), 50000)
					r.Set(gameplay.Key(89041, 1), 1)
					attacks := map[int64]*gameplay.WarAssault{1: {ID: 3, Kind: 1, UnionID: 1, City: 1002, Round: 1, Start: now.Unix(), End: now.Unix() + 7, Path: []int64{1001, 1002}, Stats: gameplay.WarSoldierStats{Soldier: 101, Count: 50000, Power: 1000000000000}}}
					raw, _ = json.Marshal(attacks)
					r.Data["war:assault"] = raw
					return nil
				})
				if er != nil {
					t.Fatal(er)
				}
				now = now.Add(7 * time.Second)
				_, er = store.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarAssaultSettle(rs[world], rs[accounts[0]], rs) })
				if er != nil {
					t.Fatal(er)
				}
				latest := recordQuery(reg).Response.Data.(map[string]any)["cityRecordL"].([]gameplay.WarCityRecord)
				if len(latest) != 2 || !latest[0].First || latest[1].First {
					t.Fatalf("recapture mislabelled first %+v", latest)
				}
			}

		})
	}
}
