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

func TestFireArmourLevelRoutePersistent(t *testing.T) {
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
	r, err := store.Transaction("fire-level-route", func() *storage.Role { return init("fire-level-route") }, func(r *storage.Role) error {

		r.Set(gameplay.Key(2004, 5900), 1)
		giants := []int64{}
		seen := map[int64]bool{}
		for _, id := range []int64{148002, 148003} {
			row := cfg.Get("Book", id)
			r.Set(gameplay.Key(13005, row.N("piece")), 10000)
			if err := e.BookDevelop(r, "active", id, 1); err != nil {
				return err
			}
			for n := int64(0); n < 5; n++ {
				for _, cost := range cfg.Tables["BookStarCost"] {
					if cost.N("quality") == cfg.Get("Item", id).N("quality") && cost.N("star") == n && !cost.B("self") {
						r.Set(gameplay.Key(13005, cost.N("cost_item")), gameplay.Get(r, gameplay.Key(13005, cost.N("cost_item")))+cost.N("cost_count"))
					}
				}
				if err := e.BookDevelop(r, "starUp", id, 1); err != nil {
					return err
				}
			}
			for _, raw := range row.A("giants") {
				g := gameconfig.Number(raw)
				r.Set(gameplay.Key(1022, g), 1)
				if !seen[g] {
					seen[g] = true
					giants = append(giants, g)
				}
			}
		}
		slots := []int64{}
		for i := range giants {
			slots = append(slots, int64(i+1))
		}
		return e.SetCombatTeam(r, slots, giants)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	ctx := &message.Context{Store: store, Engine: e, Initialize: init}
	(&Module{Context: ctx}).registerFireArmourLevel(reg)
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	frames := [][]byte{}
	call := func(n int64, data any, want bool) {
		t.Helper()
		o, er := reg.Dispatch(session, proto.Request{Sequence: n, Module: "firePowerArmour", Operation: "levelUp", Data: data})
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
	call(2, map[string]any{"type": int64(1001)}, true)
	call(3, map[string]any{"type": int64(1001)}, false)
	store.Close()
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx.Store = store
	call(4, map[string]any{"type": int64(1001)}, false)
	loaded, err := store.LoadOrCreate(r.Account, nil)
	p, perr := e.FormationData(loaded)
	if err != nil || perr != nil || len(p.Formations) == 0 || p.Formations[0].FirePowerMaxLevel != 2 {
		t.Fatal("persistence", err)
	}
	if p := os.Getenv("FIRE_LEVEL_WIRE_OUT"); p != "" {
		b, _ := json.Marshal(frames)
		if err = os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
