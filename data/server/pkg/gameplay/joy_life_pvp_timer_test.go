package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestJoyLifePVPTimerRealCapturesCapDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, activity := range []int64{814, 816, 817} {
		t.Run(fmt.Sprint(activity), func(t *testing.T) {
			now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
			e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
			a, b := open(), open()
			defer a.Close()
			defer b.Close()
			prefix := fmt.Sprintf("joy-cap-%d-%d", activity, time.Now().UnixNano())
			world, account := prefix+"w", prefix+"a"
			id := time.Now().UnixMilli() * 100
			makers := map[string]func() *storage.Role{
				world: func() *storage.Role {
					return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
				},
				account: func() *storage.Role {
					r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{"1061": int64(1), "7001": "计时修士"}}
					r.Set(Key(2004, 5150), true)
					r.Set(Key(2004, 116), true)
					r.Set(5015, 1)
					r.Set(Key(13005, 101000), 10000)
					return r
				},
			}
			command := e.JoyLifePVPLifecycleCommand
			key, typ := joyPVPKey(int64(1)), int64(220)
			endSummary := e.JoyLifePVPEnd
			if activity == 816 {
				command, key, typ, endSummary = e.JoyLifeCivilPVPLifecycleCommand, joyCivilPVPKey(1), 263, e.JoyLifeCivilPVPEnd
			}
			if activity == 817 {
				command, key, typ, endSummary = e.JoyLifeSkyPVPLifecycleCommand, joySkyPVPKey(1), 274, e.JoyLifeSkyPVPEnd
			}
			_, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				if activity == 814 {
					if _, er := e.JoyLifePracticeCommand(rs[account], "getUserDataForEnterActivity", activity); er != nil {
						return er
					}
					if _, _, er := e.JoyLifeMountCommand(rs[world], rs[account], rs, "enterSectMount", gameconfig.Row{"activityId": activity}); er != nil {
						return er
					}
				} else {
					if _, er := e.JoyLifeCivilizationCommand(rs[account], "getUserDataForEnterActivity", activity); er != nil {
						return er
					}
					if _, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[account], rs, "enterSectMount", gameconfig.Row{"activityId": activity}); er != nil {
						return er
					}
				}
				_, _, _, _, er := command(rs[world], rs[account], rs, "enterPvp", gameconfig.Row{"activityId": activity})
				return er
			})
			if err != nil {
				t.Fatal(err)
			}
			call := func(op string, args gameconfig.Row) (any, error) {
				args["activityId"] = activity
				var out any
				_, er := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					var er error
					out, _, _, _, er = command(rs[world], rs[account], rs, op, args)
					return er
				})
				return out, er
			}
			load := func() (*storage.Role, *JoyLifePVPBook) {
				w, er := a.LoadOrCreate(world, makers[world])
				if er != nil {
					t.Fatal(er)
				}
				book, er := readPrivate[*JoyLifePVPBook](w, key)
				if er != nil {
					t.Fatal(er)
				}
				return w, book
			}
			places := []gameconfig.Row{}
			for _, row := range cfg.Tables["JoylifePvpPlace"] {
				if row.N("activity_type") == typ && row.N("type") == 5 {
					places = append(places, row)
				}
			}
			sort.Slice(places, func(i, j int) bool {
				if places[i].N("seizeScore") != places[j].N("seizeScore") {
					return places[i].N("seizeScore") > places[j].N("seizeScore")
				}
				return places[i].N("id") < places[j].N("id")
			})
			if len(places) != 14 {
				t.Fatal("territory configuration", len(places))
			}
			round, _, _, _ := e.joyPVPClock()
			var endEvent JoyLifePVPEvent
			for index, place := range places {
				if _, er := call("enterPlace", gameconfig.Row{"placeId": place.N("id")}); er != nil {
					t.Fatal(er)
				}
				for i := 0; i < 2; i++ {
					now = now.Add(20 * time.Second)
					if _, er := call("getPlaceInfo", gameconfig.Row{}); er != nil {
						t.Fatal(er)
					}
				}
				now = now.Add(20 * time.Second)
				w, before := load()
				jobs, er := e.JoyLifePVPTimerJobs(w)
				if er != nil || len(jobs) != 1 {
					t.Fatal(jobs, er)
				}
				job := jobs[0]
				if index == len(places)-1 {
					rollback := errors.New("rollback cap")
					_, er = a.Transaction(world, makers[world], func(w *storage.Role) error {
						if _, er := e.AdvanceJoyLifePVPTimer(w, job); er != nil {
							return er
						}
						return rollback
					})
					if !errors.Is(er, rollback) {
						t.Fatal(er)
					}
					_, after := load()
					x, _ := json.Marshal(before)
					y, _ := json.Marshal(after)
					if string(x) != string(y) {
						t.Fatal("rollback leaked capture")
					}
				}
				var wg sync.WaitGroup
				results := make(chan []JoyLifePVPTimerDelivery, 2)
				failures := make(chan error, 2)
				for _, store := range []*storage.Store{a, b} {
					wg.Add(1)
					go func(store *storage.Store) {
						defer wg.Done()
						var deliveries []JoyLifePVPTimerDelivery
						_, er := store.Transaction(world, makers[world], func(w *storage.Role) error {
							var er error
							deliveries, er = e.AdvanceJoyLifePVPTimer(w, job)
							return er
						})
						results <- deliveries
						failures <- er
					}(store)
				}
				wg.Wait()
				close(results)
				close(failures)
				for er := range failures {
					if er != nil {
						t.Fatal(er)
					}
				}
				ends := 0
				for deliveries := range results {
					for _, delivery := range deliveries {
						if delivery.Event.Kind == 214179 {
							ends++
							endEvent = delivery.Event
							if delivery.Account != account || delivery.Audience != id {
								t.Fatal("wrong end recipient")
							}
						}
					}
				}
				if index == len(places)-1 && ends != 1 || index != len(places)-1 && ends != 0 {
					t.Fatal("duplicate/early end", index, ends)
				}
				_, after := load()
				land := after.Rounds[round].Territories[place.N("id")]
				if land.Owner != after.Rounds[round].Members[id].Camp {
					t.Fatal("real capture missing")
				}
			}
			w, book := load()
			r := book.Rounds[round]
			camp := r.Members[id].Camp
			if !r.Ended || r.EndMS != now.UnixMilli() || r.CampScore[camp] != 5600 || r.Members[id].SeizeScore != 5600 || r.Members[id].Seizes != 14 {
				t.Fatalf("cap result %+v", r)
			}
			near := []string{}
			for _, n := range r.Notices {
				if gameconfig.Number(n.Data["noticeType"]) == 14 {
					near = append(near, fmt.Sprint(n.Data["content"]))
				}
			}
			if fmt.Sprint(near) != "[1000 400 200]" {
				t.Fatal("actual score-distance notices", near)
			}
			out, err := call("getPvpInfo", gameconfig.Row{})
			if err != nil || gameconfig.Number(out.(map[string]any)["status"]) != 3 || gameconfig.Number(out.(map[string]any)["endTime"]) != r.EndMS {
				t.Fatal(out, err)
			}
			for _, op := range []string{"attack", "move", "enterPlace"} {
				if _, er := call(op, gameconfig.Row{"placeId": 5, "attackUserId": id}); !IsRefusal(er) {
					t.Fatal("ended mutation accepted", op, er)
				}
			}
			if code, _, _ := joyPVPEndPush(book, endEvent, id, round); code != 214179 {
				t.Fatal("end push absent")
			}
			if code, _, _ := joyPVPEndPush(book, endEvent, id, round+2); code != 0 {
				t.Fatal("stale round end push")
			}
			reopened := open()
			defer reopened.Close()
			rw, er := reopened.LoadOrCreate(world, makers[world])
			if er != nil {
				t.Fatal(er)
			}
			restored, er := readPrivate[*JoyLifePVPBook](rw, key)
			if er != nil || !restored.Rounds[round].Ended || restored.Rounds[round].CampScore[camp] != 5600 {
				t.Fatal("cap not durable", er)
			}
			_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				result, er := endSummary(rs[world], rs[account], activity)
				if er == nil && gameconfig.Number(result.(map[string]any)["endRound"]) != round {
					return errors.New("summary missing real round")
				}
				return er
			})
			if err != nil {
				t.Fatal(err)
			}
			_, book = load()
			if code, _, _ := joyPVPEndPush(book, endEvent, id, round); code != 0 {
				t.Fatal("read summary repeated")
			}
			// A later period scan must preserve, not reset, the old book.
			now = now.Add(7 * 24 * time.Hour)
			jobs, er := e.JoyLifePVPTimerJobs(w)
			if er != nil || len(jobs) != 0 {
				t.Fatal("old period timer", jobs, er)
			}
		})
	}
}

func TestJoyLifePVPTimerClockLeaseAndEndScope(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, activity := range []int64{814, 816, 817} {
		t.Run(fmt.Sprint(activity), func(t *testing.T) {
			now := time.Date(2026, 10, 20, 15, 44, 0, 0, time.UTC) // Sixteen minutes before the +08 day boundary.
			e := &Engine{Config: cfg, Now: func() time.Time { return now }}
			period, _, _ := e.activityPeriod()
			round, _, _, finish := e.joyPVPClock()
			key, mountKey, camp := joyPVPKey(1), joyMountKey(1), int64(1)
			if activity == 816 {
				key, mountKey, camp = joyCivilPVPKey(1), joyCivilMountKey(1), 101
			}
			if activity == 817 {
				key, mountKey, camp = joySkyPVPKey(1), joyCivilMountKey(1, 817), 201
			}
			w := &storage.Role{Account: "clock-fixture", ID: 1, Attributes: map[string]any{}}
			p := &JoyLifePVPParticipant{ID: 9, Camp: camp, Place: 5, Active: true, Visible: true, LastMS: now.UnixMilli(), Property: map[string]any{"hp": 100}}
			r := &JoyLifePVPRound{Round: round, SeizeMS: now.UnixMilli(), Members: map[int64]*JoyLifePVPParticipant{9: p}, Territories: map[int64]*JoyLifePVPTerritory{6: {Owner: camp, CapturedMS: now.Add(-5 * time.Minute).UnixMilli()}}}
			b := &JoyLifePVPBook{Period: period, Rounds: map[int64]*JoyLifePVPRound{round: r}}
			m := &JoyLifeMountWorld{Period: period, Members: map[int64]*JoyLifeMountMember{9: {ID: 9, Account: "clock-member", Sect: camp, Rank: 1}}}
			if err := writePrivate(w, key, b); err != nil {
				t.Fatal(err)
			}
			if err := writePrivate(w, mountKey, m); err != nil {
				t.Fatal(err)
			}
			advance := func() []JoyLifePVPTimerDelivery {
				jobs, er := e.JoyLifePVPTimerJobs(w)
				if er != nil || len(jobs) != 1 {
					t.Fatal(jobs, er)
				}
				out, er := e.AdvanceJoyLifePVPTimer(w, jobs[0])
				if er != nil {
					t.Fatal(er)
				}
				return out
			}
			now = now.Add(2 * time.Minute)
			advance()
			b, err = readPrivate[*JoyLifePVPBook](w, key)
			if err != nil {
				t.Fatal(err)
			}
			r = b.Rounds[round]
			if r.Territories[5].Owner != 0 || r.Territories[5].Progress[camp] != 30000 {
				t.Fatal("offline lease accrued beyond thirty seconds")
			}
			counts := map[int64]int{}
			for _, n := range r.Notices {
				counts[gameconfig.Number(n.Data["noticeType"])]++
			}
			if counts[7] != 1 || counts[13] != 1 {
				t.Fatal("timer did not produce hold/countdown notices", counts)
			}
			if jobs, er := e.JoyLifePVPTimerJobs(w); er != nil || len(jobs) != 0 {
				t.Fatal("same tick repeated", jobs, er)
			}
			now = time.Unix(finish+1, 0)
			out := advance()
			b, err = readPrivate[*JoyLifePVPBook](w, key)
			if err != nil {
				t.Fatal(err)
			}
			r = b.Rounds[round]
			if !r.Ended || r.EndMS != finish*1000 || r.Territories[5].Owner != 0 {
				t.Fatal("day cutoff/offline accrual incorrect", r)
			}
			var end JoyLifePVPEvent
			for _, d := range out {
				if d.Event.Kind == 214179 {
					end = d.Event
				}
			}
			if end.Kind != 214179 {
				t.Fatal("midnight end not published")
			}
			if code, _, _ := joyPVPEndPush(b, end, 9, round+1); code != 214179 {
				t.Fatal("previous round end lost at midnight")
			}
			b.Rounds[round+1] = &JoyLifePVPRound{Members: map[int64]*JoyLifePVPParticipant{9: {ID: 9, Active: true}}}
			if code, _, _ := joyPVPEndPush(b, end, 9, round+1); code != 0 {
				t.Fatal("old end closed active new round")
			}
			end.Period--
			if code, _, _ := joyPVPEndPush(b, end, 9, round); code != 0 {
				t.Fatal("cross-period end leaked")
			}
		})
	}
}

func TestJoyLifePVPCapStopsLaterCapture(t *testing.T) {
	const start int64 = 1000000
	r := &JoyLifePVPRound{
		SeizeMS: start, CampScore: map[int64]int64{1: 5400},
		Members: map[int64]*JoyLifePVPParticipant{
			1: {ID: 1, Camp: 1, Place: 6, Active: true, Visible: true, LastMS: start, Property: map[string]any{"hp": 100}},
			2: {ID: 2, Camp: 2, Place: 5, Active: true, Visible: true, LastMS: start, Property: map[string]any{"hp": 100}},
		},
		Territories: map[int64]*JoyLifePVPTerritory{
			5: {Progress: map[int64]int64{2: 50000}},
			6: {Progress: map[int64]int64{1: 55000}},
		},
	}
	m := &JoyLifeMountWorld{Members: map[int64]*JoyLifeMountMember{1: {Sect: 1, Rank: 1}, 2: {Sect: 2, Rank: 1}}}
	if err := joyPVPAdvanceTerritories(r, m, start+20000, func(int64) gameconfig.Row { return gameconfig.Row{"type": 5, "seizeScore": 200} }); err != nil {
		t.Fatal(err)
	}
	if !r.Ended || r.EndMS != start+5000 || r.CampScore[1] != 5600 || r.CampScore[2] != 0 || r.Territories[5].Owner != 0 || r.Territories[5].Progress[2] != 55000 {
		t.Fatal("a later low-ID capture ran before the real earlier winning capture", r)
	}
}
