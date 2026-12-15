package progression

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestSongRankOriginalWebSocketJourneyTributeAndRefusal(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC).Unix()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	account := "song-rank-wire-isolated"
	actor, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5901), 1)
		r.Set(gameplay.Key(2004, 5908), 1)
		if er := e.Grant(r, gameplay.NewAward(), 154002, 100000); er != nil {
			return er
		}
		if _, er := e.SongDevelopment(r, "invest", gameconfig.Row{"tid": int64(19), "value": int64(1)}); er != nil {
			return er
		}
		_, er := e.SongTrade(r, false, []int64{66}, []int64{10})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerSongTravel(reg)
	m.registerSongRank(reg)
	m.registerActivities(reg)
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Account = account
		s.RoleID = actor.ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	frames := map[string]string{}
	seq := int64(0)
	call := func(key, mod, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		wire, _ := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if er := ws.WriteMessage(websocket.BinaryMessage, wire); er != nil {
			t.Fatal(er)
		}
		for {
			ws.SetReadDeadline(time.Now().Add(10 * time.Second))
			_, raw, er := ws.ReadMessage()
			if er != nil {
				t.Fatal(er)
			}
			var frame map[string]any
			decoder := msgpack.NewDecoder(bytes.NewReader(raw))
			decoder.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
				n, err := d.DecodeMapLen()
				if err != nil {
					return nil, err
				}
				m := map[string]any{}
				for i := 0; i < n; i++ {
					k, er := d.DecodeInterface()
					if er != nil {
						return nil, er
					}
					v, er := d.DecodeInterface()
					if er != nil {
						return nil, er
					}
					m[fmt.Sprint(k)] = v
				}
				return m, nil
			})
			if er = decoder.Decode(&frame); er != nil {
				t.Fatal(er)
			}
			if n, _ := message.Integer(frame[""]); n == seq {
				if (frame["code"] == nil) != want {
					t.Fatal(key, frame)
				}
				frames[key] = base64.StdEncoding.EncodeToString(raw)
				return frame
			}
		}
	}
	call("login", "user", "login", nil, true)
	call("detail", "activity", "detail", map[string]any{"activityId": gameplay.SongRankActivityID}, true)
	call("unfunded", "songDynastyRank", "tribute", map[string]any{"tid": int64(154100), "count": int64(1)}, false)
	call("badType", "songDynastyRank", "tribute", map[string]any{"tid": int64(154100), "count": 1.5}, false)
	call("extraField", "songDynastyRank", "tribute", map[string]any{"tid": int64(154100), "count": int64(1), "score": 999}, false)
	call("move", "songDynasty", "moveToCity", map[string]any{"pathList": []any{int64(21)}}, true)
	saved, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	now = gameplay.Get(saved, 3164) + gameplay.Get(saved, 4164)
	call("arrive", "songDynasty", "arriveCity", nil, true)
	saved, err = store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	var tid, count int64
	for _, id := range []int64{154100, 154101, 154102} {
		if n := gameplay.Get(saved, gameplay.Key(13005, id)); n > 0 {
			tid, count = id, n
			break
		}
	}
	call("tribute", "songDynastyRank", "tribute", map[string]any{"tid": tid, "count": count}, true)
	seq--
	call("sameSequenceReplay", "songDynastyRank", "tribute", map[string]any{"tid": tid, "count": count}, true)
	seq--
	call("sameSequenceChanged", "songDynastyRank", "tribute", map[string]any{"tid": tid, "count": count + 1}, false)
	call("replaySpent", "songDynastyRank", "tribute", map[string]any{"tid": tid, "count": count}, false)
	call("rank", "activity", "getRank", map[string]any{"activityId": gameplay.SongRankActivityID, "rankTid": int64(485)}, true)
	saved, err = store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || gameplay.Get(saved, gameplay.Key(13005, tid)) != 0 {
		t.Fatal("persisted debit", err)
	}
	now += 8 * 86400
	seq = 7
	call("expiredFloor", "songDynastyRank", "tribute", map[string]any{"tid": tid, "count": count}, false)
	seq = 100
	call("newSequenceUnfunded", "songDynastyRank", "tribute", map[string]any{"tid": tid, "count": count}, false)
	call("nextWeekMove", "songDynasty", "moveToCity", map[string]any{"pathList": []any{int64(19)}}, true)
	saved, _ = store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	now = gameplay.Get(saved, 3164) + gameplay.Get(saved, 4164)
	call("nextWeekArrive", "songDynasty", "arriveCity", nil, true)
	saved, _ = store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	for _, id := range []int64{154100, 154101, 154102} {
		if gameplay.Get(saved, gameplay.Key(13005, id)) > 0 {
			call("newSequenceFunded", "songDynastyRank", "tribute", map[string]any{"tid": id, "count": int64(1)}, true)
			break
		}
	}
	if out := os.Getenv("SONG_RANK_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(map[string]any{"frames": frames, "tribute": map[string]int64{"tid": tid, "count": count}})
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
