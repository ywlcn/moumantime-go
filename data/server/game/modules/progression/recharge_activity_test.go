package progression

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestTongBaoActivityRechargeRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ mall, price, fixed, selected int64 }{{140003432, 18, 3, 360}, {140003433, 30, 6, 480}, {140003434, 68, 12, 600}} {
		t.Run(fmt.Sprint(tc.mall), func(t *testing.T) {
			dir := t.TempDir()
			st, err := storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { st.Close() }()
			e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.FixedZone("UTC+8", 8*3600)) }}
			account := fmt.Sprint("paid-activity-", tc.mall)
			r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
				// Activity 802 explicitly binds Unlock 5019; 8019 enables era scoring.
				r.Set(gameplay.Key(2004, 5019), 1)
				r.Set(gameplay.Key(2004, 8019), 1)
				return e.Grant(r, gameplay.NewAward(), 101035, tc.price+1)
			})
			if err != nil {
				t.Fatal(err)
			}
			baseline := map[int64]int64{}
			for _, id := range []int64{133081, 133082, 110021, 110130} {
				baseline[id] = gameplay.Get(r, gameplay.Key(13005, id))
			}
			reg := message.NewRegistry()
			m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
			m.registerRecharge(reg)
			m.registerActivityFramework(reg)
			s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
			var seq int64
			dispatch := func(module, op string, data map[string]any) message.Result {
				seq++
				out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: module, Operation: op, Data: data})
				if er != nil {
					t.Fatal(er)
				}
				return out
			}
			selectOffer := func(id int64) {
				// Native setSelectItems sends slotIndex - 1 for paid gift choices.
				items := []any{map[string]any{"index": 1, "selectIndex": 1}}
				if id == 140003434 {
					items = append(items, map[string]any{"index": 2, "selectIndex": 0})
				}
				out := dispatch("activity", "optionalGiftSelect", map[string]any{"activityId": 802, "mallSelectItemsMsg": map[string]any{"mallId": id, "selectItem": items}})
				if out.Response.Code != nil {
					t.Fatal("native option route", out.Response)
				}
			}
			selectOffer(tc.mall)
			payload := map[string]any{"activityId": 802, "mallId": tc.mall}
			out := dispatch("recharge", "tongBaoRecharge", payload)
			if out.Response.Code != nil {
				t.Fatal("purchase", out.Response)
			}
			checkWire := func(out message.Result) {
				wire := activityRechargeWire(t, out.Response)
				changed := wire["changed"].([]any)
				found := false
				for i := 0; i < len(changed); i += 2 {
					key, _ := message.Integer(changed[i])
					if key == 4015 {
						award := changed[i+1].(map[string]any)
						ids := award["ids"].([]any)
						counts := award["counts"].([]any)
						want := map[int64]int64{133081: tc.fixed, 133082: tc.fixed, 110021: tc.selected}
						if tc.price == 68 {
							want[110130] = 10
						}
						if len(ids) != len(want) || len(counts) != len(want) {
							t.Fatal("award shape", award)
						}
						for j, id := range ids {
							n, _ := message.Integer(id)
							count, _ := message.Integer(counts[j])
							// Award IDs are full native inventory attribute keys.
							if n%100000 != 13005 || want[n/100000] != count {
								t.Fatal("award mismatch", award, want)
							}
							delete(want, n/100000)
						}
						found = true
					}
				}
				if !found {
					t.Fatal("missing transient 4015 award")
				}
				found = false
				for _, push := range out.Pushes {
					if push.OpCode != 1002 {
						continue
					}
					p := activityRechargeWire(t, push)
					detail := p["data"].(map[string]any)["activityDataList"].([]any)[0].(map[string]any)
					id, _ := message.Integer(detail["activityId"])
					if id != 802 {
						t.Fatal("wrong detail", id)
					}
					paid := map[int64]bool{}
					for _, raw := range detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mallConfig"].([]any) {
						offer := raw.(map[string]any)
						mall := offer["mallTempMsg"].(map[string]any)
						id, _ := message.Integer(mall["id"])
						if id < 140003432 || id > 140003434 {
							continue
						}
						round, _ := message.Integer(offer["serverRound"])
						category, _ := message.Integer(mall["category"])
						limit, _ := message.Integer(mall["buyLimit"])
						price := map[int64]string{140003432: "18", 140003433: "30", 140003434: "68"}[id]
						if round != 2 || category != 1 || limit != 1 || mall["reward"] == nil || mall["rechargeId"] != price || mall["price"] != price {
							t.Fatal("native paid catalog", offer)
						}
						paid[id] = true
					}
					if len(paid) != 3 {
						t.Fatal("incomplete paid catalog", paid)
					}
					for _, raw := range detail["mallBuyCountList"].([]any) {
						buy := raw.(map[string]any)
						id, _ := message.Integer(buy["mallId"])
						if id == tc.mall {
							count, _ := message.Integer(buy["count"])
							if count != 1 {
								t.Fatal("buy count", buy)
							}
							found = true
						}
					}
				}
				if !found {
					t.Fatal("missing native 1002 count update")
				}
			}
			checkWire(out)
			// Replay the same sequence through the actual registry, not the engine.
			out, err = reg.Dispatch(s, proto.Request{Sequence: seq, Module: "recharge", Operation: "tongBaoRecharge", Data: payload})
			if err != nil || out.Response.Code != nil {
				t.Fatal("retry", out, err)
			}
			checkWire(out)
			r, err = st.LoadOrCreate(account, nil)
			if err != nil {
				t.Fatal(err)
			}
			checkState := func(r *storage.Role) {
				if gameplay.Get(r, gameplay.Key(13005, 101035)) != 1 || gameplay.Get(r, 1015) != tc.price || gameplay.Get(r, 9015) != tc.price || gameplay.Get(r, 2323) != tc.price*20 || gameplay.Get(r, gameplay.Key(1323, 5)) != tc.price || gameplay.Get(r, 4015) != 0 {
					t.Fatal("debit/VIP/era changed more than once", r.Attributes)
				}
				for id, n := range map[int64]int64{133081: tc.fixed, 133082: tc.fixed, 110021: tc.selected} {
					if gameplay.Get(r, gameplay.Key(13005, id))-baseline[id] != n {
						t.Fatal("inventory", id)
					}
				}
				if tc.price == 68 && gameplay.Get(r, gameplay.Key(13005, 110130))-baseline[110130] != 10 {
					t.Fatal("round 2 optional reward")
				}
			}
			checkState(r)
			before := r.Attributes
			out = dispatch("recharge", "tongBaoRecharge", payload)
			if out.Response.Code == nil {
				t.Fatal("limit 1 bypass", out)
			}
			r, _ = st.LoadOrCreate(account, nil)
			if !reflect.DeepEqual(before, r.Attributes) {
				t.Fatal("limit refusal mutated state")
			}
			other := int64(140003432)
			if other == tc.mall {
				other = 140003433
			}
			selectOffer(other)
			r, _ = st.LoadOrCreate(account, nil)
			before = r.Attributes
			out = dispatch("recharge", "tongBaoRecharge", map[string]any{"activityId": 802, "mallId": other})
			if out.Response.Code == nil {
				t.Fatal("insufficient balance accepted")
			}
			r, _ = st.LoadOrCreate(account, nil)
			if !reflect.DeepEqual(before, r.Attributes) {
				t.Fatal("balance refusal mutated state")
			}
			checkState(r)
			st.Close()
			st, err = storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			r, err = st.LoadOrCreate(account, nil)
			if err != nil {
				t.Fatal(err)
			}
			checkState(r)
			// Reopened storage must retain the per-offer purchase limit, not only assets.
			detail, err := e.GenericActivityDetail(r, 802)
			if err != nil {
				t.Fatal(err)
			}
			persisted := false
			for _, raw := range detail.(map[string]any)["mallBuyCountList"].([]any) {
				buy := raw.(map[string]any)
				id, _ := message.Integer(buy["mallId"])
				count, _ := message.Integer(buy["count"])
				if id == tc.mall && count == 1 {
					persisted = true
				}
			}
			if !persisted {
				t.Fatal("purchase limit lost after reopening storage")
			}
		})
	}
}

func activityRechargeWire(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := msgpack.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err = msgpack.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	return wire
}
