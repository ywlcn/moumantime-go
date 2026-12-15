package progression

import (
	"encoding/base64"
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
)

func TestEgyptStoneAddOriginalItemConsumerAndTwoWindows(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(gameplay.Key(2004, 2040), 1)
		r.Set(1113, 207)
		r.Set(gameplay.Key(13005, 110271), 10)
		for _, row := range cfg.Tables["StoneConfig"] {
			r.Set(gameplay.Key(5113, row.N("tid")), 1)
		}
		return r
	}
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerConsumables(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	s := &message.Session{Account: "egypt-stone-add", Authenticated: true}
	peer := &message.Session{Account: s.Account, Authenticated: true}
	result, err := reg.Dispatch(s, proto.Request{Sequence: 88, Module: "item", Operation: "useItem", Data: map[string]any{"tid": int64(110271), "count": int64(2)}})
	if err != nil || result.Response.Code != nil {
		t.Fatal(err, result.Response)
	}
	response, err := msgpack.Marshal(result.Response)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := ctx.PollChanges(peer)
	if err != nil {
		t.Fatal(err)
	}
	pong, err := msgpack.Marshal(map[string]any{"changed": changed})
	if err != nil {
		t.Fatal(err)
	}
	r, err := store.LoadOrCreate(s.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if file := os.Getenv("SHIGUANG_EGYPT_STONE_ADD_WIRE_OUTPUT"); file != "" {
		b, err := json.MarshalIndent(map[string]any{"response": base64.StdEncoding.EncodeToString(response), "peer": base64.StdEncoding.EncodeToString(pong), "attributes": r.Attributes}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
