package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFourSeaBoatRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792400000, 0) }}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerFourSeaBoatsWorld(reg, "boats-world")
	rules := gameplay.FourSeaBoatRules{Begin: e.Sec() - 100, End: e.Sec() + 1000, Boats: map[int64]gameplay.FourSeaBoatRule{2: {Type: 2, UnlockScore: 20}}}
	actor, err := st.Transaction("boats-actor", func() *storage.Role { return user.Initial("boats-actor") }, func(r *storage.Role) error {
		r.ID = 86699
		r.Set(gameplay.Key(2004, 2066), 1)
		r.Data = map[string]json.RawMessage{}
		b, _ := json.Marshal(gameplay.FourSeaBoatProgress{Begin: rules.Begin, Integral: 20})
		r.Data["fourSea:boats:866"] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}
	call := func(seq int64, op string, args any) message.Result {
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fourSea", Operation: op, Data: args})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	args := map[string]any{"activityId": 866, "boatId": 2}
	if call(1, "unlockBoat", args).Response.Code == nil {
		t.Fatal("missing schedule accepted")
	}
	_, err = st.Transaction("boats-world", func() *storage.Role {
		return &storage.Role{Account: "boats-world", ID: 9000866, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		b, _ := json.Marshal(rules)
		r.Data = map[string]json.RawMessage{"fourSea:boat-rules:866": b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if call(2, "selectBoat", args).Response.Code == nil {
		t.Fatal("locked boat selected")
	}
	if call(3, "unlockBoat", args).Response.Code != nil || call(3, "unlockBoat", args).Response.Code != nil {
		t.Fatal("unlock or replay refused")
	}
	if call(4, "selectBoat", args).Response.Code != nil {
		t.Fatal("select failed")
	}
	loaded, err := st.LoadOrCreate(actor.Account, func() *storage.Role { return user.Initial(actor.Account) })
	if err != nil || gameplay.Get(loaded, 10125) != 2 || gameplay.Get(loaded, gameplay.Key(9125, 2)) != 1 {
		t.Fatal("native attributes", err)
	}
	var progress gameplay.FourSeaBoatProgress
	if json.Unmarshal(loaded.Data["fourSea:boats:866"], &progress) != nil || progress.Integral != 20 {
		t.Fatal("threshold consumed score")
	}
	if call(5, "unlockBoat", map[string]any{"activityId": 866, "boatId": 2, "unlockScore": 0}).Response.Code == nil {
		t.Fatal("client threshold injected")
	}
}
