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

func TestUnionHonorClaimWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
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
	world := "\x00honor-claim-world-" + fmt.Sprint(time.Now().UnixNano())
	worldInitial := func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}
	m.registerUnionHonorWorld(reg, world)
	account := fmt.Sprintf("honor-wire-%d", time.Now().UnixNano())
	actor, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: actor.ID, Authenticated: true}
	// Dedicated fixtures add a unique guild to the test registry; never reset it.
	_, err = store.TransactionMany(map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, world: worldInitial}, func(roles map[string]*storage.Role) error {
		r := roles[account]
		r.Set(gameplay.Key(2004, 6111), 1)
		r.Set(41051, 1500)
		u, err := gameplay.ReadUnions(roles[world])
		if err != nil {
			return err
		}
		id := r.ID
		u.Guilds[id] = &gameplay.UnionData{ID: id, Level: 1, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: account, Job: 1}}}
		data, err := json.Marshal(u)
		if err != nil {
			return err
		}
		if roles[world].Data == nil {
			roles[world].Data = map[string]json.RawMessage{}
		}
		roles[world].Data["unions"] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 37, Module: "unionHonor", Operation: "claim", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("out=%+v err=%v", out, err)
		}
		return out
	}
	call(nil, false)
	call(map[string]any{"type": 1, "tid": 1.5}, false)
	call(map[string]any{"type": 1, "tid": 1, "extra": 0}, false)
	out := call(map[string]any{"type": 1, "tid": 1}, true)
	encoded, err := msgpack.Marshal(out.Response)
	if err != nil {
		t.Fatal(err)
	}
	if file := os.Getenv("UNION_HONOR_WIRE_OUT"); file != "" {
		b, _ := json.Marshal(map[string]string{"claim": base64.StdEncoding.EncodeToString(encoded)})
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	call(map[string]any{"type": 1, "tid": 1}, false)
	// A business refusal leaves the dispatch session usable.
	call(map[string]any{"type": 1, "tid": 2}, false)
	r, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(44051, 1)) != 1 || gameplay.Get(r, gameplay.Key(13005, 101000))-gameplay.Get(actor, gameplay.Key(13005, 101000)) != 500 {
		t.Fatal("missing durable claim")
	}
}
