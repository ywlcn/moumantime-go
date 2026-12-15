package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"math"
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

func TestSongDebtOriginalWireRepairAndNetDividend(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1900000000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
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
	account := fmt.Sprintf("song-debt-wire-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	role, err := s.Transaction(account, initial, func(r *storage.Role) error {
		for _, mod := range []int64{5901, 5909} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		if err := e.SongRefresh(r); err != nil {
			return err
		}
		r.Set(gameplay.Key(9164, 19), 1)
		r.Set(12164, 500)
		return e.Grant(r, gameplay.NewAward(), 154002, 10)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	a, b := &message.Session{Account: account, RoleID: role.ID, Authenticated: true}, &message.Session{Account: account, RoleID: role.ID, Authenticated: true}
	wires := map[string]string{}
	save := func(k string, v any) {
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		wires[k] = base64.StdEncoding.EncodeToString(raw)
	}
	snap, _ := role.Snapshot()
	save("peerInitialSnapshot", snap)
	call := func(k, op string, data any) {
		res, err := reg.Dispatch(a, proto.Request{Sequence: 100, Module: "songDynasty", Operation: op, Data: data})
		if err != nil || res.Response.Code != nil {
			t.Fatalf("%s %+v %v", op, res.Response, err)
		}
		save(k, res.Response)
	}
	call("repair", "repairCar", map[string]any{"count": int64(500)})
	call("depart", "moveToCity", map[string]any{"pathList": []any{int64(21)}})
	role, err = s.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	now = gameplay.Get(role, 3164) + gameplay.Get(role, 4164)
	call("arrive", "arriveCity", nil)
	call("partial", "repairCar", map[string]any{"count": 1.75})
	changed, err := ctx.PollChanges(b)
	if err != nil {
		t.Fatal(err)
	}
	save("peerChanged", changed)
	other := open()
	defer other.Close()
	saved, err := other.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(saved, 50164) != 0 || gameplay.Get(saved, gameplay.Key(13005, 154002)) <= 0 {
		t.Fatal("debt/net dividend not persisted", err)
	}
	snap, _ = saved.Snapshot()
	save("peerRelogSnapshot", snap)
	if p := os.Getenv("SHIGUANG_SONG_DEBT_WIRE"); p != "" {
		raw, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSongRepairCountNativeFractionalBoundary(t *testing.T) {
	for _, x := range []any{math.NaN(), math.Inf(1), math.Inf(-1), 0.75, -1.5, "2", true, 9007199254740992.0} {
		if _, ok := songRepairCount(x); ok {
			t.Fatal("invalid repair count", x)
		}
	}
	for _, x := range []any{1.75, float32(1.75), int64(1)} {
		if n, ok := songRepairCount(x); !ok || n != 1 {
			t.Fatal("affordable integer points lost", x, n, ok)
		}
	}
}
