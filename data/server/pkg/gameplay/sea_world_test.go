package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSeaWorldActiveDirectoryIsolationAndRefresh(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	shared := &storage.Role{Attributes: map[string]any{}}
	newRole := func(id int64) *storage.Role {
		r := &storage.Role{ID: id, Attributes: map[string]any{}}
		r.Set(5001, 29)
		r.Set(1061, 1)
		r.Set(3061, now.Unix()-86400*30)
		r.Set(Key(2004, 6141), 1)
		r.Set(Key(1022, 102001), 1)
		if err := e.SetSeaTeam(r, 5, []int64{501}, []int64{102001}); err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := newRole(1), newRole(2)
	if _, err = e.SeaWorld(shared, a, "trade", gameconfig.Row{"slotId": 1, "teamType": 5}); err != nil {
		t.Fatal(err)
	}
	s, _ := seaState(a)
	uuid := s.Ships[1].UUID
	view := func(r *storage.Role) []*SeaMatch {
		x, er := e.SeaWorld(shared, r, "getMatchList", nil)
		if er != nil {
			t.Fatal(er)
		}
		return x.(map[string]any)["list"].([]*SeaMatch)
	}
	if len(view(a)) != 0 {
		t.Fatal("self match")
	}
	list := view(b)
	if len(list) != 1 || list[0].UUID != uuid || list[0].Giant != "102001" {
		t.Fatal("actual voyage absent")
	}
	b.Set(1061, 2)
	if len(view(b)) != 0 {
		t.Fatal("cross server leak")
	}
	b.Set(1061, 1)
	for i := 0; i < 5; i++ {
		if _, err = e.SeaWorld(shared, b, "refreshMatchList", nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = e.SeaWorld(shared, b, "refreshMatchList", nil); !IsRefusal(err) {
		t.Fatal("unfunded refresh", err)
	}
	if Get(b, 5309) != 5 {
		t.Fatal("failed refresh advanced")
	}
	b.Set(Key(13005, 101000), 100)
	if _, err = e.SeaWorld(shared, b, "refreshMatchList", nil); err != nil {
		t.Fatal(err)
	}
	if Get(b, 5309) != 6 || Get(b, Key(13005, 101000)) != 50 {
		t.Fatal("refresh charge")
	}
	data, _ := json.Marshal(shared)
	var loaded storage.Role
	if err = json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	shared = &loaded
	if _, err = e.SeaWorld(shared, b, "shipRecord", gameconfig.Row{"uuid": uuid}); err != nil {
		t.Fatal("durable voyage", err)
	}
	now = time.UnixMilli(s.Ships[1].EndTime)
	if len(view(b)) != 0 {
		t.Fatal("expired match")
	}
	if _, err = e.SeaWorld(shared, b, "shipRecord", gameconfig.Row{"uuid": uuid}); !IsRefusal(err) {
		t.Fatal("expired lookup", err)
	}
}
