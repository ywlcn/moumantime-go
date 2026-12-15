package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestEvergrandeTributeNativeFixture(t *testing.T) {
	e, rules, m := evergrandeHostingFixture(t, "native-tribute")
	world, unions, actor := m["native-tribute/world"](), m["native-tribute/unions"](), m["native-tribute/member-1"]()
	actor.Set(Key(13005, 156104), 1)
	tr := EvergrandeTributeRules{Begin: rules.Begin, End: rules.End}
	if _, err := e.EvergrandeTribute(world, unions, actor, tr, "tribute", gameconfig.Row{"activityId": int64(865), "tributeItem": int64(156104), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	out, err := e.EvergrandeTribute(world, unions, actor, tr, "getUnionHomeInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := json.Marshal(out)
	expected, err := os.ReadFile("../../testdata/evergrande-tribute.json")
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if json.Unmarshal(actual, &a) != nil || json.Unmarshal(expected, &b) != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("native fixture mismatch", string(actual))
	}
}

func TestEvergrandeTributeTransactions(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	testEvergrandeTribute(t, s, s, "tribute-offline")
}
func TestEvergrandeTributeMySQL(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL configuration not supplied")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("cannot read isolated config")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing nonisolated database")
	}
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s2, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	testEvergrandeTribute(t, s, s2, fmt.Sprintf("stage2-b-tribute-%d", time.Now().UnixNano()))
}
func testEvergrandeTribute(t *testing.T, s, s2 *storage.Store, prefix string) {
	e, rules, initial := evergrandeHostingFixture(t, prefix)
	original := initial[prefix+"/member-1"]
	initial[prefix+"/member-1"] = func() *storage.Role {
		r := original()
		r.Set(Key(13005, 156104), 50)
		r.Attributes["7001"] = "测试族长"
		return r
	}
	tr := EvergrandeTributeRules{Begin: rules.Begin, End: rules.End}
	call := func(store *storage.Store, id int64, op string, args gameconfig.Row) (any, error) {
		var out any
		_, err := store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.EvergrandeTribute(rs[prefix+"/world"], rs[prefix+"/unions"], rs[fmt.Sprintf("%s/member-%d", prefix, id)], tr, op, args)
			return er
		})
		return out, err
	}
	donate := gameconfig.Row{"activityId": int64(865), "tributeItem": int64(156104), "count": int64(50)}
	if _, err := call(s, 1, "tribute", donate); err != nil {
		t.Fatal(err)
	}
	if _, err := call(s, 1, "tribute", donate); !IsRefusal(err) {
		t.Fatal("insufficient item accepted", err)
	}
	rev := gameconfig.Row{"activityId": int64(865), "tributeUid": int64(1)}
	if _, err := call(s, 1, "revTribute", rev); !IsRefusal(err) {
		t.Fatal("own tribute accepted", err)
	}
	if _, err := call(s, 2, "revTribute", gameconfig.Row{"activityId": int64(865), "tributeUid": int64(0)}); !IsRefusal(err) {
		t.Fatal("locked oneclick accepted", err)
	}
	var wg sync.WaitGroup
	errors := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			if i%2 == 1 {
				store = s2
			}
			_, err := call(store, 2, "revTribute", rev)
			errors <- err
		}(i)
	}
	wg.Wait()
	close(errors)
	success, refused := 0, 0
	for err := range errors {
		if err == nil {
			success++
		} else if IsRefusal(err) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || refused != 7 {
		t.Fatalf("concurrent collect %d/%d", success, refused)
	}
	for uid := int64(2); uid <= 11; uid++ {
		if uid == 11 {
			if _, err := call(s, 2, "revTribute", gameconfig.Row{"activityId": int64(865), "tributeUid": int64(0)}); !IsRefusal(err) {
				t.Fatal("one-click unlocked at ten instead of above ten", err)
			}
		}
		if _, err := call(s, 2, "revTribute", gameconfig.Row{"activityId": int64(865), "tributeUid": uid}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := call(s2, 2, "revTribute", gameconfig.Row{"activityId": int64(865), "tributeUid": int64(0)}); err != nil {
		t.Fatal(err)
	}
	home, err := call(s, 2, "getUnionHomeInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	view := home.(map[string]any)
	if view["exp"] != int64(3000) || view["selfRevCount"] != int64(50) || view["canRevLvAward"] != true {
		t.Fatal("home mismatch", view)
	}
	if _, err := call(s, 2, "revTributeLvAward", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := call(s2, 2, "revTributeLvAward", nil); !IsRefusal(err) {
		t.Fatal("level claim duplicated", err)
	}
	actor, err := s2.LoadOrCreate(prefix+"/member-2", initial[prefix+"/member-2"])
	if err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 156101)) != 1 {
		t.Fatal("level reward mismatch")
	}
	donor, err := s2.LoadOrCreate(prefix+"/member-1", initial[prefix+"/member-1"])
	if err != nil || Get(donor, Key(13005, 156104)) != 0 {
		t.Fatal("donation deduction mismatch", err)
	}
	// Exhausted donation and duplicate claims did not increase the shared experience.
	home, err = call(s2, 2, "getUnionHomeInfo", nil)
	if err != nil || home.(map[string]any)["exp"] != int64(3000) {
		t.Fatal("rollback failure", err)
	}
	tr.End = e.Sec()
	if _, err := call(s, 2, "getUnionHomeInfo", nil); !IsRefusal(err) {
		t.Fatal("closed activity accepted", err)
	}
	t.Log("real config: 50 item donation; two stores/eight claim contenders produce one grant; one-click unlock, level idempotency and rollback verified")
}
