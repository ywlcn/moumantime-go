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
	"time"
)

func TestEgyptRiverDailyOriginalConsumersAndTwoWindows(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(gameplay.Key(2004, 2040), 1)
		r.Set(gameplay.Key(2004, 2048), 1)
		r.Set(1113, 207)

		r.Set(gameplay.Key(20113, 814), 1)
		r.Set(gameplay.Key(20113, 804), 1)
		r.Set(gameplay.Key(21113, 804), 1)
		r.Set(gameplay.Key(38113, 804), 5)
		r.Set(gameplay.Key(2004, 2054), 1)
		r.Set(gameplay.Key(3120, 4), true)
		r.Set(34113, (now.Unix()+28800)/86400-8)
		for _, row := range cfg.Tables["StoneConfig"] {
			r.Set(gameplay.Key(5113, row.N("tid")), 1)
		}

		return r
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerEgypt(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	s := &message.Session{Account: "egypt-river-daily-wire", Authenticated: true}
	peer := &message.Session{Account: s.Account, Authenticated: true}
	events := []any{}
	call := func(op string, data any, valid bool) {
		t.Helper()
		before, err := store.LoadOrCreate(s.Account, func() *storage.Role { return initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		result, err := reg.Dispatch(s, proto.Request{Sequence: 98, Module: "egypt", Operation: op, Data: data})
		if err != nil || (result.Response.Code == nil) != valid {
			t.Fatal(op, err, result.Response)
		}
		if !valid {
			return
		}
		after, err := store.LoadOrCreate(s.Account, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := msgpack.Marshal(result.Response)
		if err != nil {
			t.Fatal(err)
		}
		changed, err := ctx.PollChanges(peer)
		if err != nil {
			t.Fatal(err)
		}
		pong, err := msgpack.Marshal(map[string]any{"changed": changed, "t": now.UnixMilli()})
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, map[string]any{"operation": op, "request": data, "at": now.Unix(), "before": before.Attributes, "attributes": after.Attributes, "response": base64.StdEncoding.EncodeToString(response), "peer": base64.StdEncoding.EncodeToString(pong)})
	}

	call("getAdAward", nil, true)
	call("watchAllAd", nil, true)
	call("watchAllAd", nil, true)
	call("refreshRiverGift", nil, true)
	call("getRiverGift", nil, true)
	now = now.Add(12 * time.Hour)
	call("watchAllAd", nil, true)
	if output := os.Getenv("SHIGUANG_EGYPT_RIVER_DAILY_WIRE_OUTPUT"); output != "" {
		b, err := json.MarshalIndent(events, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
