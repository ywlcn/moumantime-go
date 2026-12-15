package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestEvergrandeHostingRejectsStaleEstateAndUnsafeMoney(t *testing.T) {
	const prefix = "evergrande-hosting-period"
	e, rules, initial := evergrandeHostingFixture(t, prefix)
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	world, unions, actor := prefix+"/world", prefix+"/unions", prefix+"/member-2"
	call := func(op string) (any, error) {
		var out any
		_, err := st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.EvergrandeHosting(rs[world], rs[unions], rs[actor], rs, rules, op, gameconfig.Row{"activityId": int64(865), "unionId": int64(77), "memberId": int64(2), "type": int64(1), "oldState": int64(0)})
			return er
		})
		return out, err
	}
	for _, tc := range []struct {
		name               string
		begin, coins, cost int64
	}{
		{"previous period", rules.Begin - 1, 200, 81},
		{"unknown period", 0, 200, 81},
		{"unsafe coin count", rules.Begin, 9007199254740992, 0},
		{"total overflow", rules.Begin, 9007199254740991, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
				rs[actor].Set(Key(13005, 156103), tc.coins)
				h := EvergrandeHoldings{Begin: tc.begin}
				if tc.cost != 0 {
					h.Estates = []EvergrandeHolding{{PurchaseCost: tc.cost}}
				}
				return writePrivate(rs[actor], "evergrande:holdings:865", h)
			})
			if err != nil {
				t.Fatal(err)
			}
			beforeWorld, _ := st.LoadOrCreate(world, initial[world])
			beforeActor, _ := st.LoadOrCreate(actor, initial[actor])
			if _, err := call("modifyHosting"); !IsRefusal(err) {
				t.Fatalf("invalid assets accepted: %v", err)
			}
			st.Close()
			st, err = storage.New(dir)
			if err != nil {
				t.Fatal(err)
			}
			afterWorld, _ := st.LoadOrCreate(world, initial[world])
			afterActor, _ := st.LoadOrCreate(actor, initial[actor])
			if !reflect.DeepEqual(beforeWorld, afterWorld) || !reflect.DeepEqual(beforeActor, afterActor) {
				t.Fatal("refused assets committed hosting state or changed property")
			}
		})
	}
	_, err = st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		rs[actor].Set(Key(13005, 156103), 200)
		return writePrivate(rs[actor], "evergrande:holdings:865", EvergrandeHoldings{Begin: rules.Begin, Estates: []EvergrandeHolding{{PurchaseCost: 81}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := call("modifyHosting")
	if err != nil {
		t.Fatal(err)
	}
	infos := out.(map[string]any)["infos"].([]EvergrandeHostingInfo)
	if len(infos) != 1 || infos[0].Money != 281 || infos[0].State != 1 {
		t.Fatal("current period estates not projected", infos)
	}
}
