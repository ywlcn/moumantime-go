package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

// Fixture is emitted by executing the original MFourSea.sail wrapper, not a
// hand-written approximation of its request contract.
func TestLocalFourSeaNativeSailMultipliers(t *testing.T) {
	raw, err := os.ReadFile("testdata/four_sea_native_sail_requests.json")
	if err != nil {
		t.Fatal(err)
	}
	var inputs []map[string]any
	if err = json.Unmarshal(raw, &inputs); err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range inputs {
		multiple := gameconfig.Number(input["useCnt"])
		if multiple == 0 {
			multiple = 1
		}
		t.Run(fmt.Sprint(multiple), func(t *testing.T) {
			now := time.Unix(1792980300, 0)
			engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
			dir := t.TempDir()
			st, err := storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { st.Close() }()
			account := "native-sail"
			r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
				r.ID = 92001
				r.Set(1061, 1)
				r.Set(gameplay.Key(2004, 2066), 1)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			ctx := &message.Context{Store: st, Engine: engine, Initialize: user.Initial}
			reg := message.NewRegistry()
			(&Module{Context: ctx}).RegisterHandlers(reg)
			s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
			seq := int64(100)
			call := func(op string, args map[string]any, success bool) message.Result {
				t.Helper()
				seq++
				if args == nil {
					args = map[string]any{"activityId": 866}
				}
				out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fourSea", Operation: op, Data: args})
				if err != nil || (out.Response.Code == nil) != success {
					t.Fatalf("%s: %#v %v", op, out, err)
				}
				return out
			}
			inventory := func(id int64) int64 {
				r, _ := st.LoadOrCreate(account, func() *storage.Role { return nil })
				return gameplay.Get(r, gameplay.Key(13005, id))
			}
			call("enterAct", nil, true)
			gold := inventory(100000)
			for _, invalid := range []int64{1, 2, 4, 9007199254740991} {
				call("explore", map[string]any{"activityId": 866, "useCnt": invalid}, false)
			}
			out := call("explore", input, true)
			if inventory(125010) != 30-multiple {
				t.Fatal("native multiplier did not debit exact energy")
			}
			event, _ := json.Marshal(out.Response.Data.(map[string]any)["eventDoingInfo"])
			var decoded map[string]any
			_ = json.Unmarshal(event, &decoded)
			if gameconfig.Number(decoded["useCnt"]) != multiple {
				t.Fatal("event did not freeze effective multiplier")
			}
			replay, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fourSea", Operation: "explore", Data: input})
			if err != nil || replay.Response.Code != nil || inventory(125010) != 30-multiple {
				t.Fatal("explore receipt double debit", err)
			}
			st.Close()
			st, err = storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			ctx.Store = st
			entered := call("enterAct", nil, true)
			restored, _ := json.Marshal(entered.Response.Data.(map[string]any)["userData"].(map[string]any)["eventDoingInfo"])
			if string(event) != string(restored) {
				t.Fatal("restart changed multiplier or generated event")
			}
			for i := 0; i < 10; i++ {
				result := call("executeExplore", nil, true)
				if gameconfig.Number(result.Response.Data.(map[string]any)["blood"]) == 0 {
					break
				}
				now = now.Add(time.Minute)
				if i == 9 {
					t.Fatal("event never settled")
				}
			}
			if inventory(100000) != gold+100*multiple || inventory(125007) != 10*multiple || inventory(125011) != 10*multiple {
				t.Fatal("settlement did not scale actual inventory", inventory(100000)-gold, inventory(125007), inventory(125011))
			}
			settlementSeq := seq
			replay, err = reg.Dispatch(s, proto.Request{Sequence: settlementSeq, Module: "fourSea", Operation: "executeExplore", Data: map[string]any{"activityId": 866}})
			if err != nil || replay.Response.Code != nil || inventory(125011) != 10*multiple {
				t.Fatal("settlement receipt duplicated multiplied reward", err)
			}
			call("executeExplore", nil, false)
			st.Close()
			st, err = storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			ctx.Store = st
			call("enterAct", nil, true)
			if inventory(125011) != 10*multiple {
				t.Fatal("reopen changed multiplied reward")
			}
			if multiple == 3 {
				traded := false
				for step := 2; step <= 15; step++ {
					if inventory(125010) < 3 {
						now = now.Add(2700 * time.Second)
						call("enterAct", nil, true)
					}
					out := call("explore", input, true)
					raw, _ := json.Marshal(out.Response.Data.(map[string]any)["eventDoingInfo"])
					var event map[string]any
					_ = json.Unmarshal(raw, &event)
					id := gameconfig.Number(event["eventId"])
					item := int64(0)
					if id == 2001 {
						item = 125012
					}
					if id == 2002 {
						item = 125013
					}
					if item > 0 && inventory(item) < 3 {
						call("executeExplore", nil, false)
						call("playerActionExplore", map[string]any{"activityId": 866, "action": 2}, true)
						continue
					}
					beforeItem, beforeBox := int64(0), inventory(125018)
					if item > 0 {
						beforeItem = inventory(item)
					}
					for attack := 0; attack < 10; attack++ {
						result := call("executeExplore", nil, true)
						if gameconfig.Number(result.Response.Data.(map[string]any)["blood"]) == 0 {
							break
						}
						now = now.Add(time.Minute)
					}
					if item > 0 {
						if inventory(item) != beforeItem-3 || inventory(125018) != beforeBox+3 {
							t.Fatal("triple trade did not consume and produce three real items")
						}
						beforeGold := inventory(100000)
						call("playerOpenBox", map[string]any{"activityId": 866, "boxId": 125018, "count": 3}, true)
						if inventory(125018) != beforeBox || inventory(100000) != beforeGold+300 {
							t.Fatal("three produced boxes not actually consumable")
						}
						traded = true
						break
					}
				}
				if !traded {
					t.Fatal("seeded real exploration did not supply triple trade chain")
				}
			}
		})
	}
}
