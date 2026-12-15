package game_test

import (
	"encoding/json"
	"reflect"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestOtherHouseSnapshotUsesTargetOnly(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	item := cfg.Tables["HouseItem"][0]
	tid := item.N("tid")
	scene := item.N("scene")
	showKey := scene*1000 + item.N("slot")
	target, err := s.Transaction("house-target", func() *storage.Role { return user.Initial("house-target") }, func(r *storage.Role) error {
		r.Set(1061, 55)
		r.Set(4300, 2)
		r.Set(gameplay.Key(1300, tid), 3)
		r.Set(gameplay.Key(3300, 1), 1)
		r.Set(gameplay.Key(18300, scene), 1)
		r.Set(gameplay.Key(2300, showKey), tid)
		r.Attributes["private-note"] = "not-public"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := s.LoadOrCreate("house-viewer", func() *storage.Role { return user.Initial("house-viewer") })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	call := func(server int64) message.Result {
		out, err := reg.Dispatch(&message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "other", Operation: "getOtherHouseInfo", Data: map[string]any{"roleId": target.ID, "serverId": server}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if call(54).Response.Code == nil {
		t.Fatal("wrong server")
	}
	out := call(55)
	if out.Response.Code != nil {
		t.Fatal(out.Response.Code)
	}
	want := map[string]any{"houseLv": int64(2), "itemList": []map[string]int64{{"tid": tid, "lv": 3}}, "suitList": []map[string]int64{{"tid": 1, "lv": 1}}, "sceneList": []int64{scene}, "showList": []map[string]int64{{"showKey": showKey, "tid": tid}}}
	if !reflect.DeepEqual(out.Response.Data, want) {
		t.Fatalf("public snapshot: %#v", out.Response.Data)
	}
	after, err := s.LoadOrCreate(target.Account, func() *storage.Role { return user.Initial(target.Account) })
	beforeJSON, _ := json.Marshal(target.Attributes)
	afterJSON, _ := json.Marshal(after.Attributes)
	if err != nil || string(beforeJSON) != string(afterJSON) {
		t.Fatal("public query mutated target", err)
	}
}

func TestOtherCollectionsOwnedDataAndServerValidation(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	mate, pet := cfg.Tables["Mate"][0], cfg.Tables["Pet"][0]
	target, err := s.Transaction("other-target", func() *storage.Role { return user.Initial("other-target") }, func(r *storage.Role) error {
		r.Set(1061, 55)
		r.Set(gameplay.Key(1023, mate.N("tid")), 1)
		r.Set(gameplay.Key(2023, mate.N("tid")), 123)
		r.Set(gameplay.Key(1071, pet.N("tid")), 1)
		r.Set(gameplay.Key(2071, pet.N("tid")), 7)
		r.Set(gameplay.Key(3071, pet.N("tid")), 2)
		r.Set(gameplay.Key(7071, pet.N("tid")), 1)
		ploy := cfg.Tables["Ploy"][0]
		r.Set(gameplay.Key(3122, ploy.N("childType")), ploy.N("tid"))
		r.Set(gameplay.Key(2122, ploy.N("childType")), 3)
		// Illustration ownership is not an equipped strategy.
		r.Set(gameplay.Key(1122, cfg.Tables["Ploy"][1].N("tid")), 9)
		r.Set(gameplay.Key(10093, 1), 1)
		r.Set(gameplay.Key(4093, 1), 1)
		r.Set(gameplay.Key(3093, 1), cfg.Tables["AssistQuality"][0].N("tid"))
		for _, name := range cfg.Tables["AssistName"] {
			if name.N("slot") == 1 {
				r.Set(gameplay.Key(5093, 1), name.N("tid"))
				break
			}
		}
		r.Set(gameplay.Key(25093, 101), 1)
		r.Set(gameplay.Key(6093, 101), 0)
		r.Set(gameplay.Key(7093, 101), 500)
		// A rolled but inactive property and recruitment candidates are not public.
		r.Set(gameplay.Key(6093, 102), 0)
		r.Set(gameplay.Key(7093, 102), 1000)
		for _, slot := range cfg.Tables["AssistSlot"] {
			if slot.N("type") == 1 {
				r.Set(gameplay.Key(10093, slot.N("tid")), 1)
				r.Set(gameplay.Key(4093, slot.N("tid")), 1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := s.LoadOrCreate("other-viewer", func() *storage.Role { return user.Initial("other-viewer") })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	for _, op := range []string{"getOtherMateInfo", "getOtherPetInfo", "getOtherAssistInfo", "getOtherPloyInfo"} {
		call := func(server int64) message.Result {
			t.Helper()
			out, err := reg.Dispatch(&message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "other", Operation: op, Data: map[string]any{"roleId": target.ID, "serverId": server}})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		if call(54).Response.Code == nil {
			t.Fatal("wrong server accepted")
		}
		out := call(55)
		if out.Response.Code != nil {
			t.Fatal(out.Response.Code)
		}
		list := out.Response.Data.([]any)
		if len(list) != 1 {
			t.Fatal("unowned collection entry")
		}
		row := list[0].(map[string]any)
		if op == "getOtherMateInfo" {
			if row["charm"] != int64(123) || row["skin"] != mate.N("default_skin") {
				t.Fatal("mate public fields", row)
			}
		} else if op == "getOtherPloyInfo" {
			if row["ployTid"] != cfg.Tables["Ploy"][0].N("tid") || row["level"] != int64(3) || len(row) != 2 {
				t.Fatal("strategy public fields", row)
			}
		} else if op == "getOtherAssistInfo" {
			props := row["propList"].([]any)
			if row["tid"] != int64(1) || row["lv"] != int64(1) || len(props) != 1 {
				t.Fatal("advisor public fields", row)
			}
			p := props[0].(map[string]any)
			if p["prop"] != int64(101) || p["index"] != int64(0) || p["value"].(int64) <= 0 {
				t.Fatal("advisor property projection", p)
			}
		} else {
			if row["lv"] != int64(7) || row["star"] != int64(2) || row["inSlot"] != true {
				t.Fatal("pet public fields", row)
			}
		}
		if _, ok := row["account"]; ok {
			t.Fatal("private identity exposed")
		}
	}
}
