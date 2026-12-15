package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampVariantScoreUsesOwnedTerritory(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC) }}
	actor := &storage.Role{ID: 1001, Account: "variant-score", Attributes: map[string]any{}}
	shared := &storage.Role{ID: 9001, Account: "variant-score-world", Attributes: map[string]any{}}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Members: map[int64]UnionMember{1001: {ID: 1001, Account: actor.Account}}}, 72: {ID: 72, Members: map[int64]UnionMember{1002: {ID: 1002, Account: "peer"}}}}}
	if err = writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{859, 860, 861} {
		p, _ := SixCampVariant(id)
		actor.Set(Key(2004, p.Module), 1)
		if _, err = e.SixCampVariantCommand(shared, actor, "enter", gameconfig.Row{"activityId": id, "floorId": int64(10000), "groupId": int64(1)}); err != nil {
			t.Fatal(err)
		}
	}
	query := func(id int64) gameconfig.Row {
		t.Helper()
		out, err := e.SixCampVariantCommand(shared, actor, "getGroupScoreList", gameconfig.Row{"activityId": id, "unionId": int64(71)})
		if err != nil {
			t.Fatal(err)
		}
		return gameconfig.Row(out.(map[string]any)["groupScoreInfoList"].([]any)[0].(map[string]any))
	}
	p, _ := SixCampVariant(860)
	v, _, err := e.sixCampVariantWorld(shared, p)
	if err != nil {
		t.Fatal(err)
	}
	g := v.Groups[1]
	var captured int64
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") != p.Map {
			continue
		}
		canonical, er := e.sixCampVariantCanonical(p, tile.N("tid"))
		if er != nil {
			t.Fatal(er)
		}
		if g.Tiles[canonical] == nil {
			captured = canonical
			break
		}
	}
	if captured == 0 {
		t.Fatal("no fixture territory")
	}
	// Explicit ownership fixture stands in for a committed march result.
	g.Tiles[captured] = &SixCampVariantTile{Camp: v.Unions[72].Camp, HeldAt: e.Sec()}
	if err = writePrivate(shared, sixCampVariantKey(860, "world"), v); err != nil {
		t.Fatal(err)
	}
	row := query(860)
	if row.N("score") != 100 || row.N("rank") != 2 {
		t.Fatal("opponent territory not ranked", row)
	}
	for _, id := range []int64{859, 861} {
		if row = query(id); row.N("score") != 100 || row.N("rank") != 1 {
			t.Fatal("cross variant score contamination", id, row)
		}
	}
	v, _, err = e.sixCampVariantWorld(shared, p)
	if err != nil {
		t.Fatal(err)
	}
	v.Groups[1].Tiles[captured].Camp = v.Unions[71].Camp
	if err = writePrivate(shared, sixCampVariantKey(860, "world"), v); err != nil {
		t.Fatal(err)
	}
	row = query(860)
	if row.N("score") != 200 || row.N("rank") != 1 {
		t.Fatal("changed ownership ignored", row)
	}
}
