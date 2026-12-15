package gameplay

import (
	"shiguang/pkg/gameconfig"
	"testing"
	"time"
)

func TestLycheeRaceActualRoutesCityBuffsAndArrival(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	start := int64(1792800000)
	for _, route := range cfg.Tables["LycheeRoute"] {
		line := route.N("tid")
		before, er := e.LycheeRaceLine(line, 0, start, start-1)
		if er != nil {
			t.Fatal(er)
		}
		if before["distance"] != float64(0) || before["endMs"] != int64(0) {
			t.Fatal("early motion", before)
		}
		first, _ := e.LycheeRaceLine(line, 0, start, start+60)
		expected := float64(cfg.Get("LycheeDonate", 1).N("speed")) * float64(1000+route.N("speed_ratio")) / 1000 * 60
		if first["distance"] != expected {
			t.Fatal("route speed", line, first, expected)
		}
		late, er := e.LycheeRaceLine(line, 0, start, start+48*3600)
		if er != nil {
			t.Fatal(er)
		}
		if late["endMs"].(int64) <= start*1000 || late["distance"] != float64(route.N("line_length")) || len(late["buffInfoList"].([]any)) != len(route.A("city")) {
			t.Fatal("route did not finish cities", line, late)
		}
		again, _ := e.LycheeRaceLine(line, 0, start, start+72*3600)
		if again["endMs"] != late["endMs"] || again["leftLyChee"] != late["leftLyChee"] {
			t.Fatal("arrived cargo decayed", again, late)
		}
	}
}

func TestLycheeRaceAutomaticLinesOnlyRealGuilds(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	start := int64(1792800000)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(start+80000, 0) }}
	rr := &LycheeRoomRound{Start: start, Unions: map[int64]*LycheeRoomUnion{101: {LineID: 6}}}
	season := &LycheeSeason{Entrants: map[int64]*LycheeEntrant{}}
	registry := &UnionRegistry{Guilds: map[int64]*UnionData{}}
	for id := int64(101); id <= 107; id++ {
		group := int64(1)
		if id == 107 {
			group = 2
		}
		season.Entrants[id] = &LycheeEntrant{UnionID: id, GroupIndex: group}
		registry.Guilds[id] = &UnionData{ID: id}
	}
	season.Entrants[108] = &LycheeEntrant{UnionID: 108, GroupIndex: 2}
	if err = e.lycheeAutoAssign(rr, season, registry, start); err != nil {
		t.Fatal(err)
	}
	if len(rr.Unions) != 7 || rr.Unions[101].LineID != 6 || rr.Unions[108] != nil {
		t.Fatal("fabricated guild or replaced selection", rr)
	}
	seen := map[int64]bool{}
	for id := int64(101); id <= 106; id++ {
		line := rr.Unions[id].LineID
		if line < 1 || line > 6 || seen[line] {
			t.Fatal("duplicate assignment", rr)
		}
		seen[line] = true
	}
	if err = e.lycheeAutoAssign(rr, season, registry, start); err != nil || rr.Unions[101].LineID != 6 {
		t.Fatal("assignment replay changed", err)
	}
}
