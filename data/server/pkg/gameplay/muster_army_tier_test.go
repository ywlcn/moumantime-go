package gameplay

import (
	"encoding/base64"
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMusterArmyTierConsumer(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	wire := map[string]string{}
	for mode := int64(1); mode <= 3; mode++ {
		r := &storage.Role{ID: 91802, Account: "stage2-a-muster-tier", Attributes: map[string]any{}}
		r.Set(Key(2004, 5022), true)
		if _, err = e.MusterArmy(r, "enter", nil, nil); err != nil {
			t.Fatal(err)
		}
		st, _ := e.musterState(r, false)
		st.Morale = 300
		st.Maps[mode-1].Quest.Progress = map[int64]int64{1: 1, 2: 2, 3: 0, 4: 0}
		if err = e.saveMuster(r, st); err != nil {
			t.Fatal(err)
		}
		view, er := e.MusterArmy(r, "toggle", map[string]int64{"type": mode}, nil)
		if er != nil {
			t.Fatal(er)
		}
		m := view.(map[string]any)["chessboard"].([]musterMap)[mode-1]
		if m.Quest.Progress[4*(mode-1)+2] != 2 {
			t.Fatal("lost old progress", m)
		}
		m.Quest.Progress[2] = 999
		st, _ = e.musterState(r, false)
		if st.Maps[mode-1].Quest.Progress[2] != 2 {
			t.Fatal("view aliases private state")
		}
		for _, row := range m.Board {
			for _, id := range row {
				if id < 4*(mode-1)+1 || id > 4*mode {
					t.Fatal("wrong tier", id)
				}
			}
		}
		from, to, _, ok := musterHint(st.Maps[mode-1].Board)
		if !ok {
			t.Fatal("missing hint")
		}
		out, er := e.MusterArmy(r, "kill", map[string]int64{"fromx": int64(from.X), "fromy": int64(from.Y), "tox": int64(to.X), "toy": int64(to.Y)}, nil)
		if er != nil {
			t.Fatal(er)
		}
		if Get(r, Key(13005, 135002)) != 120-[]int64{1, 10, 30}[mode-1] {
			t.Fatal("changed tier price")
		}
		kill := out.(map[string]any)["kill"].(map[string]any)
		for _, raw := range kill["rounds"].([]any) {
			round := raw.(map[string]any)
			for _, row := range round["chessboard"].(musterBoard) {
				for _, id := range row {
					if id < 4*(mode-1)+1 || id > 4*mode {
						t.Fatal("wrong refill", id)
					}
				}
			}
			for _, stage := range round["stages"].([]any) {
				for _, record := range stage.(map[string]any)["kills"].([]any) {
					id := record.(map[string]any)["type"].(int64)
					if id < 4*(mode-1)+1 || id > 4*mode {
						t.Fatal("wrong kill", id)
					}
				}
			}
		}
		st, _ = e.musterState(r, false)
		for _, row := range st.Maps[mode-1].Board {
			for _, id := range row {
				if id < 1 || id > 4 {
					t.Fatal("private migration corruption")
				}
			}
		}
		snapshot, er := e.MusterArmySnapshot(r)
		if er != nil {
			t.Fatal(er)
		}
		q := snapshot.(map[string]any)["chessboard"].([]musterMap)[mode-1].Quest
		for id := int64(1); id <= 4; id++ {
			if q.Progress[id+4*(mode-1)] != st.Maps[mode-1].Quest.Progress[id] {
				t.Fatal("relogin progress")
			}
		}
		data, er := msgpack.Marshal(map[string]any{"view": snapshot, "kill": out})
		if er != nil {
			t.Fatal(er)
		}
		wire[string(rune('0'+mode))] = base64.StdEncoding.EncodeToString(data)
	}
	if p := os.Getenv("MUSTER_TIER_WIRE"); p != "" {
		data, er := json.Marshal(wire)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, data, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
