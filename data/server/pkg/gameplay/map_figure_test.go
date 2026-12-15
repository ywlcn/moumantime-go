package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMapUnlockOriginalConditions(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err := e.UnlockMapType(r, 1); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{2, 3, 4, 5, 6, 7, -1} {
		if !IsRefusal(e.UnlockMapType(r, id)) {
			t.Fatal("premature map unlock", id)
		}
	}
	for id, guide := range map[int64]int64{3: 3101, 4: 2040, 5: 3150, 7: 5901} {
		r.Set(Key(2004, guide), 1)
		if err := e.UnlockMapType(r, id); err != nil {
			t.Fatal(id, err)
		}
	}
	r.Set(Key(1012, 679), 1)
	if !IsRefusal(e.UnlockMapType(r, 2)) {
		t.Fatal("missing server gate accepted")
	}
	r.Set(Key(13061, 2), 1)
	if err := e.UnlockMapType(r, 2); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(1012, 1001), 1)
	if !IsRefusal(e.UnlockMapType(r, 6)) {
		t.Fatal("missing stage gate accepted")
	}
	r.Set(Key(1157, 3), 1)
	if err := e.UnlockMapType(r, 6); err != nil {
		t.Fatal(err)
	}
	for _, row := range cfg.Tables["MapType"] {
		if Get(r, Key(14020, row.N("tid"))) != 1 {
			t.Fatal("lost map", row)
		}
	}
}

func TestSeaCountryOpensAfterFullShipsOrClosedVoyage(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1762000000, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(1012, 679), 1)
	e.reconcileSeaCountry(r)
	if Get(r, Key(14020, 2)) != 0 {
		t.Fatal("unfinished ships opened the sea country")
	}
	if err = writePrivate(r, "voyage-build:v1", voyageBuildState{Built: 4}); err != nil {
		t.Fatal(err)
	}
	e.reconcileSeaCountry(r)
	if Get(r, Key(13061, 2)) != 1 || Get(r, Key(14020, 2)) != 1 {
		t.Fatal("full ships did not open the sea country")
	}
	closed := &Engine{Config: cfg, RotateActivities: true, Now: func() time.Time { return time.Unix(1762000000, 0) }}
	var opened bool
	for week := 0; week < 12; week++ {
		now := time.Unix(1762000000, 0).Add(time.Duration(week*8*24) * time.Hour)
		closed.Now = func() time.Time { return now }
		if closed.rotationAllows(VoyageBuildActivityID) {
			continue
		}
		opened = true
		waiting := &storage.Role{Attributes: map[string]any{}}
		waiting.Set(Key(1012, 679), 1)
		closed.reconcileSeaCountry(waiting)
		if Get(waiting, Key(14020, 2)) != 1 {
			t.Fatal("closed voyage left the sea country shut")
		}
		break
	}
	if !opened {
		t.Fatal("voyage stayed open every sampled week")
	}
}

func TestLeaderFigureAllConfiguredOwnershipAndExpiry(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(2000000000, 0) }}
	for _, row := range cfg.Tables["LeaderFigure"] {
		r := &storage.Role{Attributes: map[string]any{}}
		id := row.N("tid")
		r.Set(9003, row.N("sex"))
		if !IsRefusal(e.UseFigure(r, id)) {
			t.Fatal("unowned figure accepted", id)
		}
		switch row.N("need") {
		case 1:
			r.Set(1007, row.N("param"))
		case 8:
			parent := cfg.Get("LeaderFigure", row.N("belongTo"))
			if len(parent.A("item")) == 0 {
				t.Fatal("missing figure parent", id)
			}
			r.Set(Key(34003, gameconfig.Number(parent.A("item")[0])), row.N("param"))
		case 0:
			timed := false
			for _, item := range row.A("item") {
				itemID := gameconfig.Number(item)
				r.Set(Key(34003, itemID), 1)
				if cfg.Get("Item", itemID).N("duration_time") > 0 {
					timed = true
				}
			}
			if timed {
				r.Set(Key(20003, id), e.Sec()-1)
				if !IsRefusal(e.UseFigure(r, id)) {
					t.Fatal("expired figure accepted", id)
				}
				r.Set(Key(20003, id), e.Sec())
			}
		default:
			t.Fatal("new figure unlock rule", row)
		}
		if err := e.UseFigure(r, id); err != nil {
			t.Fatal(id, err)
		}
		if err := e.UseFigure(r, id); err != nil {
			t.Fatal("replay", err)
		}
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var loaded storage.Role
		if err = json.Unmarshal(b, &loaded); err != nil {
			t.Fatal(err)
		}
		if Get(&loaded, 3003) != id {
			t.Fatal("lost figure", id)
		}
		if row.N("sex") != 0 {
			r.Set(9003, 3-row.N("sex"))
			if !IsRefusal(e.UseFigure(r, id)) {
				t.Fatal("wrong sex accepted", id)
			}
		}
	}
}
