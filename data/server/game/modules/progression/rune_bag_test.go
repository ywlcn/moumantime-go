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

	"github.com/vmihailenco/msgpack/v5"
)

func TestRuneBagAdapterPushesInstancesBothWindows(t *testing.T) {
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
		r.Set(gameplay.Key(13005, 122132), 2)
		return r
	}
	ctx := &message.Context{Engine: e, Store: store, Initialize: initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).registerConsumables(reg)
	reg.BroadcastResult = ctx.BroadcastResult
	s := &message.Session{Account: "rune-bag-wire", Authenticated: true}
	peer := &message.Session{Account: s.Account, Authenticated: true}
	out, err := reg.Dispatch(s, proto.Request{Sequence: 88, Module: "item", Operation: "useItem", Data: map[string]any{"tid": int64(122132), "count": int64(2)}})
	if err != nil || out.Response.Code != nil {
		t.Fatal(err, out.Response)
	}
	response, err := msgpack.Marshal(out.Response)
	if err != nil {
		t.Fatal(err)
	}
	pack := func(pushes []proto.Push) []string {
		frames := []string{}
		count := 0
		var clientStones []gameplay.RuneStoneInfo
		gainEvents := 0
		for _, push := range pushes {
			if push.OpCode == 20470002 {
				if count != 1 {
					t.Fatal("gain arrived before authoritative snapshot")
				}
				clientStones = append(clientStones, push.Data.([]gameplay.RuneStoneInfo)...)
				gainEvents++
			}
			if push.OpCode != 20470001 {
				continue
			}
			count++
			d, ok := push.Data.(gameplay.RuneData)
			clientStones = append([]gameplay.RuneStoneInfo{}, d.Stones...)
			if !ok || len(d.Stones) != 2 {
				t.Fatal("bag snapshot instances missing")
			}
			for _, stone := range d.Stones {
				if len(stone.PropList) != 2 {
					t.Fatal("bag property count")
				}
			}
			b, err := msgpack.Marshal(push)
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, base64.StdEncoding.EncodeToString(b))
		}
		if count != 1 {
			t.Fatal("bag must refresh both sender and peer exactly once", count)
		}
		if gainEvents != 1 || len(clientStones) != 2 {
			t.Fatal("native concat duplicated stones or missed event", gainEvents, clientStones)
		}
		return frames
	}
	own, peers := pack(out.Pushes), pack(ctx.Drain(peer))
	if path := os.Getenv("SHIGUANG_RUNE_BAG_WIRE_OUTPUT"); path != "" {
		b, err := json.MarshalIndent(map[string]any{"response": base64.StdEncoding.EncodeToString(response), "own": own, "peer": peers}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
