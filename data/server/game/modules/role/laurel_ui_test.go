package role

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestLaurelNativeDisplaySettingsAndOwnership(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	account := "laurel-display"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(5001, 29); r.Set(gameplay.Key(13005, 110356), 5); return e.Sync(r) })
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sess := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(pairs []any, want bool) {
		t.Helper()
		seq++
		out, er := reg.Dispatch(sess, proto.Request{Module: "role", Operation: "updateDt", Sequence: seq, Data: pairs})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatal(pairs, out.Response.Code, er)
		}
	}
	detail, err := e.GenericActivityDetail(r, gameplay.LaurelActivityID)
	if err != nil {
		t.Fatal(err)
	}
	period := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mainConfig"].(map[string]any)["beginTime"].(int64)
	flower := "1|0|0|0|0|0|0|0|0|0|0|0|0"
	call([]any{int64(3312), period, int64(2312), flower, int64(6312), true, int64(7312), false, int64(8312), false, int64(9312), false, int64(13312), true, int64(14312), false, int64(1312), true}, true)
	for _, pairs := range [][]any{
		{int64(2312), "1|0"}, {int64(2312), "2|0|0|0|0|0|0|0|0|0|0|0|0"}, {int64(2312), int64(1)},
		{int64(3312), period - 86400000}, {int64(6312), int64(2)}, {int64(106312), true},
		{gameplay.Key(4312, gameplay.LaurelActivityID), int64(999)}, {gameplay.Key(5312, gameplay.LaurelActivityID), int64(999)},
		{gameplay.Key(12312, gameplay.LaurelActivityID), int64(999)}, {int64(15312), true},
	} {
		call(pairs, false)
	}
	st.Close()
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	ctx.Store = reopened
	loaded, err := reopened.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || loaded.Attributes["2312"] != flower || gameplay.Get(loaded, 3312) != period || gameplay.Get(loaded, 6312) != 1 || gameplay.Get(loaded, 1312) != 1 {
		t.Fatal("display preferences did not survive reopen", err)
	}
	if gameplay.Get(loaded, gameplay.Key(4312, gameplay.LaurelActivityID)) != 0 || gameplay.Get(loaded, gameplay.Key(12312, gameplay.LaurelActivityID)) != 0 {
		t.Fatal("client changed authoritative counters")
	}
	_, err = reopened.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		w := &storage.Role{Account: "laurel-test-world", ID: 9000000000868, Attributes: map[string]any{}}
		_, _, _, er := e.LaurelCommand(w, r, "prayer", gameconfig.Row{"ten": true})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call([]any{int64(1312), false}, false)
	call([]any{int64(1312), true, int64(10312), true}, true)
	// The native UI flushes animation flags separately from its gameplay calls.
	// A delayed drawing=true or the second axe's chargeUp=true remains harmless
	// even when the authoritative round has already settled.
	settled := false
	for box := int64(0); box < 5; box++ {
		_, err = reopened.TransactionMany(map[string]func() *storage.Role{
			account: func() *storage.Role { return user.Initial(account) },
			"laurel-ui-world": func() *storage.Role {
				return &storage.Role{Account: "laurel-ui-world", ID: 9000000000868, Attributes: map[string]any{}}
			},
		}, func(rs map[string]*storage.Role) error {
			out, _, _, er := e.LaurelCommand(rs["laurel-ui-world"], rs[account], "openBox", gameconfig.Row{"boxId": box})
			if er == nil {
				settled = len(out.(map[string]any)["reward"].(*gameplay.Award).IDs) > 0
			}
			return er
		})
		if err != nil {
			t.Fatal(err)
		}
		if settled {
			break
		}
	}
	if !settled {
		t.Fatal("animation fixture did not settle")
	}
	call([]any{int64(10312), true, int64(11312), true}, true)
	call([]any{int64(10312), false, int64(11312), false}, true)
	loaded, err = reopened.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || gameplay.Get(loaded, gameplay.Key(13005, 110356)) != 0 || gameplay.Get(loaded, gameplay.Key(4312, gameplay.LaurelActivityID)) != 5 {
		t.Fatal("display update changed paid prayer", err)
	}
}
