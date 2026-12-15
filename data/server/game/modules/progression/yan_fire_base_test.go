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

func TestYanFireBaseWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC) }}
	var store *storage.Store
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		store, err = storage.OpenConfig(config)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	prefix := fmt.Sprintf("yan-wire-%d", time.Now().UnixNano())
	world, account := prefix+"-world", prefix+"-actor"
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		r := roles[account]
		r.Set(gameplay.Key(2004, 5038), 1)
		u, err := gameplay.ReadUnions(roles[world])
		if err != nil {
			return err
		}
		u.Guilds[r.ID] = &gameplay.UnionData{ID: r.ID, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: account, Job: 1}}}
		b, err := json.Marshal(u)
		if err != nil {
			return err
		}
		if roles[world].Data == nil {
			roles[world].Data = map[string]json.RawMessage{}
		}
		roles[world].Data["unions"] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerYanFireBaseWorld(reg, world)
	session := &message.Session{Account: account, RoleID: roles[account].ID, Authenticated: true}
	wires := map[string]string{}
	call := func(op string, data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 37, Module: "yanFire", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %+v %v", op, out, err)
		}
		if want {
			b, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(b)
		}
	}
	call("getPlayerData", map[string]any{"activityId": 813}, false)
	call("getPlayerData", 813.5, false)
	call("getPlayerData", 813, true)
	call("enterChoose", map[string]any{"activityId": 813, "extra": 0}, false)
	call("enterChoose", map[string]any{"activityId": 813}, true)
	call("selectChoose", map[string]any{"activityId": 813, "campId": 4}, false)
	call("selectChoose", map[string]any{"activityId": 813, "campId": 2}, true)
	call("selectChoose", map[string]any{"activityId": 813, "campId": 2}, false)
	call("syncPlayerDt", 813, true)
	if path := os.Getenv("YAN_FIRE_WIRE_OUT"); path != "" {
		b, err := json.Marshal(wires)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := store.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 16195) != 2 {
		t.Fatal("camp projection missing")
	}
}
