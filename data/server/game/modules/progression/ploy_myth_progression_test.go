package progression

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

func TestPloyMythProgressionRoutesEconomyAndWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerPloyMythProgression(reg)
	account := "ploy-myth-wire"
	r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		for _, mod := range []int64{5005, 8005, 8033} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		r.Set(gameplay.Key(13005, 123092), 1000)
		r.Set(gameplay.Key(16122, 123100), 1)
		r.Set(gameplay.Key(9122, 123100), true)
		r.Set(3012, 1)
		r.Set(5012, now+500000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	wires := map[string]string{}
	call := func(key, op string, args any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: 47, Module: "ploy", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out, err)
		}
		b, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		wires[key] = base64.StdEncoding.EncodeToString(b)
		return out
	}
	front := call("mythFrontLvUp", "mythFrontLvUp", map[string]any{"tid": 1}, true)
	if len(front.Response.Changed) == 0 {
		t.Fatal("front state delta absent")
	}
	call("frontRepeated", "mythFrontLvUp", map[string]any{"tid": 1}, false)
	call("frontUnsupported", "mythFrontLvUp", map[string]any{"tid": 2}, false)
	call("mythPloyLevelUp", "mythPloyLevelUp", map[string]any{"tid": 123091}, false)
	call("mythAuxiliaryLvUp", "mythAuxiliaryLvUp", map[string]any{"tid": 123100}, false)
	call("mythPloyReset", "mythPloyReset", map[string]any{"tid": 123100}, false)
	call("initialStates", "economyPloyGetStates", nil, true)
	for _, key := range []string{"use1", "use2", "use3"} {
		call(key, "economyPloyUseSkill", map[string]any{"tid": 123100}, true)
	}
	call("useExhausted", "economyPloyUseSkill", map[string]any{"tid": 123100}, false)
	call("claim", "economyPloyClaimMythReward", map[string]any{"tid": 123100}, true)
	call("duplicateClaim", "economyPloyClaimMythReward", map[string]any{"tid": 123100}, false)
	now += 180000
	call("recoveredStates", "economyPloyGetStates", nil, true)
	call("malformed", "economyPloyUseSkill", map[string]any{"tid": 123100, "extra": 1}, false)
	r, err = store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, 5012) != 1800000000+500000-27000*3 || gameplay.Get(r, gameplay.Key(13005, 123092)) != 985 {
		t.Fatal("wire route assets/effect not durable")
	}
	if file := os.Getenv("SHIGUANG_PLOY_MYTH_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
