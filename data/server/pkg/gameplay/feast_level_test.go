package gameplay

import (
	"encoding/json"
	"testing"
)

func TestFeastEarnedLevelRecoveryAndNotices(t *testing.T) {
	e, w, actor, _ := feastFixture(t)
	for _, tc := range []struct{ exp, level int64 }{{19, 1}, {30, 2}, {1120, 3}} {
		state, err := e.feastWorld(w)
		if err != nil {
			t.Fatal(err)
		}
		// Reproduce a previously persisted ledger with XP but an old level.
		state.Members[actor.ID].Level = 1
		state.Members[actor.ID].Exp = tc.exp
		if err = writePrivate(w, "feast:v1", state); err != nil {
			t.Fatal(err)
		}
		before, err := e.FeastEventState(w)
		if err != nil {
			t.Fatal(err)
		}
		inventory := Get(actor, Key(13005, 172401))
		if _, err = e.Feast(w, actor, nil, "enter", nil); err != nil {
			t.Fatal(err)
		}
		if Get(actor, 5316) != tc.level || Get(actor, 9316) != tc.exp || Get(actor, Key(13005, 172401)) != inventory {
			t.Fatal("recovery altered earned XP or wrong level", tc, actor.Attributes)
		}
		notices, err := e.FeastNotices(w, before)
		if err != nil {
			t.Fatal(err)
		}
		upgrades := 0
		for _, n := range notices {
			if n.Opcode == 26200705 {
				if n.Account != actor.Account {
					t.Fatal("wrong owner")
				}
				upgrades += len(n.Data.(map[string]any)["infoList"].([]any))
			}
		}
		if upgrades != int(tc.level-1) {
			t.Fatal("missing sequential level notifications", tc, notices)
		}
		if tc.level >= 2 && Get(actor, Key(4316, 172103)) == 0 {
			t.Fatal("new crop unlock missing")
		}
		before, _ = e.FeastEventState(w)
		raw, _ := json.Marshal(actor.Attributes)
		if _, err = e.Feast(w, actor, nil, "enter", nil); err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(actor.Attributes)
		if string(raw) != string(after) {
			t.Fatal("re-enter changed grants or projection")
		}
		notices, _ = e.FeastNotices(w, before)
		for _, n := range notices {
			if n.Opcode == 26200705 {
				t.Fatal("duplicate level notification")
			}
		}
	}
}
