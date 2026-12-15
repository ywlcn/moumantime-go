package progression

import (
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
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

func TestFireArmourEffectRoutePersistent(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	init := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.Set(5001, 99)
		r.Set(3061, e.Sec()-365*86400)
		r.Set(gameplay.Key(2004, 5103), 1)
		r.Set(gameplay.Key(2004, 6144), 1)
		r.Set(gameplay.Key(1022, 102029), 1)
		return r
	}
	r, err := store.Transaction("fire-effect-route", func() *storage.Role { return init("fire-effect-route") }, func(r *storage.Role) error {
		for i := 0; i < 100; i++ {
			if err := e.GrantTreasure(r, gameplay.NewAward(), 136041, 1); err != nil {
				return err
			}
			items, err := e.TreasureSnapshot(r)
			if err != nil {
				return err
			}
			item := items[len(items)-1]
			matched := false
			for _, p := range item.SpecialEffectMap {
				if p.SpecialEffectID == 350 {
					matched = true
				}
			}
			if !matched {
				continue
			}
			if _, err = e.TreasureWearEquipment(r, []gameplay.TreasureWear{{ID: item.ID, GiantID: 102029}}); err != nil {
				if gameplay.IsRefusal(err) {
					continue
				}
				return err
			}
			return e.SetCombatTeam(r, []int64{1}, []int64{102029})
		}
		return gameplay.Deny("bounded fixture draw exhausted")
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Store: store, Engine: e, Initialize: init}
	(&Module{Context: ctx}).registerFireArmourEffect(reg)
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	frames := [][]byte{}
	call := func(n int64, data any, want bool) {
		t.Helper()
		o, er := reg.Dispatch(session, proto.Request{Sequence: n, Module: "firePowerArmour", Operation: "effectLevelUp", Data: data})
		if er != nil {
			t.Fatal(er)
		}
		if (o.Response.Code == nil) != want {
			t.Fatal(o.Response)
		}
		b, er := msgpack.Marshal(o.Response)
		if er != nil {
			t.Fatal(er)
		}
		frames = append(frames, b)
	}
	call(1, map[string]any{}, false)
	// A matching treasure cannot bypass the original module gate.
	call(20, nil, false)
	locked, er := store.LoadOrCreate(r.Account, nil)
	if er != nil || gameplay.Get(locked, 4166) != 0 || gameplay.Get(locked, 8166) != 0 {
		t.Fatal("closed module changed state", er)
	}
	// Explicit kernel-only fixture, not a naturally reachable cfg556 unlock.
	_, er = store.Transaction(r.Account, nil, func(x *storage.Role) error { x.Set(gameplay.Key(2004, 6145), 1); return nil })
	if er != nil {
		t.Fatal(er)
	}
	call(2, nil, true)
	call(3, nil, false)
	store.Close()
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx.Store = store
	call(4, nil, false)
	loaded, err := store.LoadOrCreate(r.Account, nil)
	if err != nil || gameplay.Get(loaded, 4166) != 1 || gameplay.Get(loaded, 8166) != 1 {
		t.Fatal("persistence", err)
	}
	if p := os.Getenv("FIRE_EFFECT_WIRE_OUT"); p != "" {
		b, _ := json.Marshal(frames)
		if err = os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
