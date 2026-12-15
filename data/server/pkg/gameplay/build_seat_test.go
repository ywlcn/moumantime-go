package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestBuildSeatConfiguredConditionsAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	if len(cfg.Tables["BuildSeat"]) == 0 {
		t.Fatal("missing seats")
	}
	for _, seat := range cfg.Tables["BuildSeat"] {
		r := &storage.Role{Attributes: map[string]any{}}
		id, build := seat.N("tid"), seat.N("build")
		con := seat.A("unlock_con")
		if gameconfig.Number(con[0]) != 41 {
			t.Fatal("unexpected condition", id)
		}
		args := con[1].([]any)
		need := gameconfig.Number(args[0])
		if err := e.UnlockBuildSeat(r, id); !IsRefusal(err) {
			t.Fatal("locked building", id, err)
		}
		r.Set(Key(3020, build), 1)
		r.Set(Key(4020, build), need-1)
		if err := e.UnlockBuildSeat(r, id); !IsRefusal(err) {
			t.Fatal("below threshold", id, err)
		}
		r.Set(Key(4020, build), need)
		if err := e.UnlockBuildSeat(r, id); err != nil {
			t.Fatal(id, err)
		}
		r.Set(Key(4020, build), 0)
		if err := e.UnlockBuildSeat(r, id); err != nil {
			t.Fatal("replay", err)
		}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var loaded storage.Role
		if err := json.Unmarshal(data, &loaded); err != nil {
			t.Fatal(err)
		}
		if Get(&loaded, Key(11020, id)) != 1 {
			t.Fatal("lost seat", id)
		}
	}
	if err := e.UnlockBuildSeat(&storage.Role{}, -1); !IsRefusal(err) {
		t.Fatal("unknown seat")
	}
}
