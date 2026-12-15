package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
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

func TestSongAutoConfigOriginalWireTwoWindowsAndRelogin(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer s.Close()
	account := fmt.Sprintf("song-auto-config-wire-%d", time.Now().UnixNano())
	role, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5901), 1)
		if err := e.Grant(r, gameplay.NewAward(), 154002, 100000); err != nil {
			return err
		}
		r.Set(gameplay.Key(2096, 5), true)
		return e.SongRefresh(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}, &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	wires := map[string]string{}
	save := func(key string, data any) {
		raw, err := msgpack.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	snapshot, err := role.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("peerInitialSnapshot", snapshot)
	call := func(key, op string, data any, want bool) {
		out, err := reg.Dispatch(a, proto.Request{Sequence: 96, Module: "songDynasty", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out.Response, err)
		}
		if want {
			save(key, out.Response)
		}
	}
	call("bad", "setAutoCityLine", map[string]any{"line": 1.5, "cityList": []any{int64(19)}}, false)
	call("line", "setAutoCityLine", map[string]any{"line": int64(1), "cityList": []any{int64(19), int64(21)}}, true)
	call("goods", "setAutoBuyGoods", map[string]any{"line": int64(1), "city": int64(19), "goods": []any{int64(66)}, "counts": []any{int64(10)}}, true)
	call("import", "setAutoBuyCityAndGoods", map[string]any{"line": int64(1), "dataList": []any{map[string]any{"city": int64(21), "buyList": []any{int64(75)}, "countList": []any{int64(2)}}, map[string]any{"city": int64(19), "buyList": []any{int64(66)}, "countList": []any{int64(3)}}}}, true)
	changed, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changed)
	call("foreign", "setAutoBuyGoods", map[string]any{"line": int64(1), "city": int64(21), "goods": []any{int64(66)}, "counts": []any{int64(1)}}, false)
	other := open()
	defer other.Close()
	saved, err := other.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(76164, 10066)) != 3 || gameplay.Get(saved, gameplay.Key(76164, 10075)) != 2 {
		t.Fatal("automatic route purchases lost")
	}
	snapshot, err = saved.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("peerRelogSnapshot", snapshot)
	if p := os.Getenv("SHIGUANG_SONG_AUTO_CONFIG_WIRE"); p != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
