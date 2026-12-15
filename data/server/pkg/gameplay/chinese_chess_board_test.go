package gameplay

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestChineseChessVisibleBoardAndLegacyRoundTrip(t *testing.T) {
	e, r := cnFixture(t)
	if _, err := e.ChineseChess(r, "enter", nil); err != nil {
		t.Fatal(err)
	}
	s, _ := e.cnState(r)
	s.Game = &cnGame{No: 1, Step: 4, Score: 30, Spawned: 4,
		Self: cnPiece{0, 0, 0, 1006}, Chess: []cnPiece{{8, 0, 3, 1003}}, Next: []cnPiece{{6, 3, 4, 1004}}}
	if err := e.cnSave(r, s); err != nil {
		t.Fatal(err)
	}
	assets, _ := json.Marshal(r.Attributes)
	if _, err := e.ChineseChess(r, "enter", nil); err != nil {
		t.Fatal(err)
	}
	s, _ = e.cnState(r)
	if s.Game.Chess[0] != (cnPiece{7, 0, 3, 1003}) || s.Game.Step != 4 || s.Game.Score != 30 || s.Game.Spawned != 4 || s.Used != 1 || s.Game.Settled != nil {
		t.Fatalf("legacy progress changed: %+v", s.Game)
	}
	after, _ := json.Marshal(r.Attributes)
	if string(assets) != string(after) {
		t.Fatal("entry awarded or consumed assets")
	}
	raw, _ := json.Marshal(r)
	if err := json.Unmarshal(raw, r); err != nil {
		t.Fatal(err)
	}
	first, _ := json.Marshal(s.Game)
	if _, err := e.ChineseChess(r, "enter", nil); err != nil {
		t.Fatal(err)
	}
	s, _ = e.cnState(r)
	second, _ := json.Marshal(s.Game)
	if string(first) != string(second) {
		t.Fatal("repair not idempotent")
	}
	for _, xy := range [][2]int64{{8, 0}, {0, 9}} {
		if _, err := e.ChineseChess(r, "move", cnMove(xy[0], xy[1], false)); !IsRefusal(err) {
			t.Fatal("accepted outside UI", xy)
		}
	}
	// The now-visible elephant naturally defeats a rook two diagonal squares away.
	for _, xy := range [][2]int64{{5, 0}, {5, 2}} {
		if _, err := e.ChineseChess(r, "move", cnMove(xy[0], xy[1], false)); err != nil {
			t.Fatal(err)
		}
	}
	s, _ = e.cnState(r)
	if s.Game.Status != 1 || s.Game.Killer.ID != 1003 {
		t.Fatal("natural death unavailable")
	}
}

func TestChineseChessBoardBoundsAndDeadCompatibility(t *testing.T) {
	for j := 0; j < 100; j++ {
		g := cnNew(1)
		for g.Spawned < 9 {
			for _, p := range append(append([]cnPiece{g.Self}, g.Chess...), g.Next...) {
				if p.X < 0 || p.X >= cnBoardWidth || p.Y < 0 || p.Y >= cnBoardHeight {
					t.Fatal("invisible piece", p)
				}
			}
			g.Chess = append(g.Chess, g.Next...)
			if err := cnQueue(g); err != nil {
				t.Fatal(err)
			}
		}
	}
	g := &cnGame{Status: 1, Score: 90, Step: 5, Revives: 1, Self: cnPiece{8, 9, 0, 1006}, Killer: &cnPiece{8, 9, 2, 1005}, Chess: []cnPiece{{8, 9, 2, 1005}, {7, 8, 3, 1001}}, Next: []cnPiece{{8, 8, 4, 1002}}}
	if err := cnFitBoard(g); err != nil {
		t.Fatal(err)
	}
	if g.Self.X != g.Killer.X || g.Self.Y != g.Killer.Y || g.Chess[0] != *g.Killer || g.Chess[1] != (cnPiece{7, 8, 3, 1001}) || g.Score != 90 || g.Revives != 1 {
		t.Fatalf("lost dead-state relationship %+v", g)
	}
	before, _ := json.Marshal(g)
	if err := cnFitBoard(g); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(g)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("repair moved valid positions")
	}
}
