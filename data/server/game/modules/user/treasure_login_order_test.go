package user

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"strings"
	"testing"
	"time"
)

func TestTreasureEquippedBootstrapBeforeLoginAndRelogin(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const account = "treasure-login-order"
	// Test bootstrap ordering with an equippable pool. High-tier random combat
	// effects may legitimately be refused before login by the battle runtime.
	const treasureID int64 = 136001
	role, err := store.Transaction(account, func() *storage.Role { return Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5103), 1)
		r.Set(3061, time.Now().Unix()-365*86400)
		if er := e.Grant(r, gameplay.NewAward(), 102029, 1); er != nil {
			return er
		}
		if er := e.GrantTreasure(r, gameplay.NewAward(), treasureID, 1); er != nil {
			return er
		}
		items, er := e.TreasureSnapshot(r)
		if er != nil {
			return er
		}
		_, er = e.TreasureWearEquipment(r, []gameplay.TreasureWear{{ID: items[0].ID, GiantID: 102029}})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: Initial, ValidateTicket: func(token string, id int64) (string, bool) { return account, token == "test" && id == role.ID }}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	var export map[string]any
	for attempt := 0; attempt < 2; attempt++ {
		conn, _, er := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
		if er != nil {
			t.Fatal(er)
		}
		wire, er := msgpack.Marshal(map[string]any{"": int64(41), "mod": "user", "op": "login", "data": map[string]any{"playerId": role.ID, "token": "test"}})
		if er != nil {
			t.Fatal(er)
		}
		if er = conn.WriteMessage(websocket.BinaryMessage, wire); er != nil {
			t.Fatal(er)
		}
		treasureSeen := false
		var treasureData []gameplay.TreasureInfo
		ops := []int64{}
		for n := 0; n < 20; n++ {
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, b, er := conn.ReadMessage()
			if er != nil {
				t.Fatal(er)
			}
			var frame map[string]msgpack.RawMessage
			if er = msgpack.Unmarshal(b, &frame); er != nil {
				t.Fatal(er)
			}
			var seq, op int64
			if v := frame[""]; len(v) > 0 {
				if er = msgpack.Unmarshal(v, &seq); er != nil {
					t.Fatal(er)
				}
			}
			if v := frame["opCode"]; len(v) > 0 {
				if er = msgpack.Unmarshal(v, &op); er != nil {
					t.Fatal(er)
				}
			}
			ops = append(ops, op)
			if op == 5013001 {
				if treasureSeen {
					t.Fatal("duplicate treasure bootstrap")
				}
				treasureSeen = true
				if er = msgpack.Unmarshal(frame["data"], &treasureData); er != nil {
					t.Fatal(er)
				}
			}
			if seq == 41 {
				if len(frame["code"]) > 0 {
					t.Fatal(frame)
				}
				if !treasureSeen {
					t.Fatal("login resolved before equipped treasure snapshot")
				}
				break
			}
			if n == 19 {
				t.Fatal("login response absent")
			}
		}
		conn.Close()
		current, er := store.LoadOrCreate(account, func() *storage.Role { panic("role missing") })
		if er != nil {
			t.Fatal(er)
		}
		items, er := e.TreasureSnapshot(current)
		if er != nil {
			t.Fatal(er)
		}
		if len(items) != 1 || items[0].Tid != treasureID || items[0].GiantID != 102029 || gameplay.Get(current, gameplay.Key(40022, 102029)) != items[0].ID {
			t.Fatal("login changed equipment")
		}
		export = map[string]any{"opcodesBeforeAndIncludingLogin": ops, "treasures": treasureData, "giantId": int64(102029), "instanceId": items[0].ID, "relogin": attempt == 1}
	}
	if file := os.Getenv("TREASURE_LOGIN_CONSUMER_OUT"); file != "" {
		b, er := json.MarshalIndent(export, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, append(b, '\n'), 0600); er != nil {
			t.Fatal(er)
		}
	}
}
