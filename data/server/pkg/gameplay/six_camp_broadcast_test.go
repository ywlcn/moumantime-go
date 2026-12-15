package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampStreakResetAndBoundedNotices(t *testing.T) {
	w := &storage.Role{Account: "streak", Attributes: map[string]any{}}
	scope := SixCampCaptureNotice{Activity: 812, Period: 100, Group: 1, Union: 1, TargetUnion: 2, Player: 10, TargetPlayer: 20}
	for i := 0; i < 5; i++ {
		if err := sixCampArmyResult(w, scope, 1, 1, 10, 0); err != nil {
			t.Fatal(err)
		}
	}
	rows, _ := readPrivate[[]SixCampCaptureNotice](w, sixCampBroadcastKey)
	if len(rows) != 6 || rows[5].Type != 2 || rows[5].Count != 5 {
		t.Fatal(rows)
	}
	// A tie is not a win, and a subsequent victory begins a new streak.
	if err := sixCampArmyResult(w, scope, 1, 1, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := sixCampArmyResult(w, scope, 1, 1, 10, 0); err != nil {
		t.Fatal(err)
	}
	rows, _ = readPrivate[[]SixCampCaptureNotice](w, sixCampBroadcastKey)
	if len(rows) != 7 || rows[6].Count != 1 {
		t.Fatal(rows)
	}
	scope.Period++
	if err := sixCampArmyResult(w, scope, 1, 1, 10, 0); err != nil {
		t.Fatal(err)
	}
	rows, _ = readPrivate[[]SixCampCaptureNotice](w, sixCampBroadcastKey)
	if rows[len(rows)-1].Count != 1 {
		t.Fatal("period leaked streak")
	}
	for i := 0; i < 140; i++ {
		if err := appendSixCampNotice(w, scope); err != nil {
			t.Fatal(err)
		}
	}
	rows, _ = readPrivate[[]SixCampCaptureNotice](w, sixCampBroadcastKey)
	if len(rows) != 128 || rows[127].Sequence != 148 {
		t.Fatal("history unbounded or cursor reset", len(rows))
	}
}

func TestSixCampVariantRealDefenderBroadcast(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, activity := range []int64{859, 860, 861} {
		t.Run(fmt.Sprint(activity), func(t *testing.T) {
			now := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
			e := &Engine{Config: cfg, Now: func() time.Time { return now }}
			start, _, _ := e.activityPeriod()
			now = time.Unix(start+3*3600, 0)
			w := &storage.Role{Account: "variant-broadcast-world", Attributes: map[string]any{}}
			u := &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Members: map[int64]UnionMember{1: {ID: 1, Account: "one"}}}, 72: {ID: 72, Members: map[int64]UnionMember{2: {ID: 2, Account: "two"}}}}}
			if err := writePrivate(w, "unions", u); err != nil {
				t.Fatal(err)
			}
			p, _ := SixCampVariant(activity)
			for id, account := range map[int64]string{1: "one", 2: "two"} {
				r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
				r.Set(Key(2004, p.Module), 1)
				if _, err := e.SixCampVariantCommand(w, r, "enter", gameconfig.Row{"activityId": activity, "floorId": 10000, "groupId": 1}); err != nil {
					t.Fatal(err)
				}
			}
			v, _, err := e.sixCampVariantWorld(w, p)
			if err != nil {
				t.Fatal(err)
			}
			g := v.Groups[1]
			var tile int64
			for _, row := range cfg.Tables["SixCampTile"] {
				if row.N("mapType") == p.Map && row.N("city") == 0 {
					tile, err = e.sixCampVariantCanonical(p, row.N("tid"))
					if err != nil {
						t.Fatal(err)
					}
					break
				}
			}
			if tile == 0 {
				t.Fatal("missing fixture tile")
			}
			g.Tiles[tile] = &SixCampVariantTile{Camp: v.Players[2].Camp}
			v.Players[1].Troops[1] = &SixCampVariantTroop{Tid: 101, Count: 20, Path: &SixCampPathInfo{PlayerID: 1, SoldierType: 1, ArriveMs: now.UnixMilli() - 1, PathList: []int64{tile, tile}}}
			v.Players[2].Troops[1] = &SixCampVariantTroop{Tid: 101, Count: 10, Tile: tile}
			if err = e.sixCampVariantMarch(w, v, g, p, 1, u); err != nil {
				t.Fatal(err)
			}
			if v.Players[1].Troops[1].Count != 10 || v.Players[2].Troops[1].Count != 0 || v.Players[2].Merit != 10 || g.Tiles[tile].Camp != v.Players[1].Camp {
				t.Fatal("missing real attrition/merit/capture")
			}
			if err = writePrivate(w, sixCampVariantKey(activity, "world"), v); err != nil {
				t.Fatal(err)
			}
			notices, err := SixCampCapturePushes(w, 2, 0, w.Account)
			if err != nil || len(notices) != 2 {
				t.Fatal(len(notices), err)
			}
			_, payload, err := notices[1].Refresh(w)
			if err != nil || payload.(map[string]any)["broadList"].([]any)[0].(map[string]any)["broadType"] != 4 {
				t.Fatal(payload, err)
			}
			if err = e.sixCampVariantMarch(w, v, g, p, 1, u); err != nil {
				t.Fatal(err)
			}
			if cursor, _ := SixCampBroadcastCursor(w); cursor != 2 {
				t.Fatal("poll replay", cursor)
			}
			v.Players[2].Group = 2
			if err = writePrivate(w, sixCampVariantKey(activity, "world"), v); err != nil {
				t.Fatal(err)
			}
			if op, _, err := notices[0].Refresh(w); err != nil || op != 0 {
				t.Fatal("stale group notice", op, err)
			}
		})
	}
}
