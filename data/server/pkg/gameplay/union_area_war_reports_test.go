package gameplay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionAreaWarReportsLocal(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	shared := &storage.Role{Attributes: map[string]any{}}
	players := map[string]*storage.Role{}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
	for i, acc := range []string{"reports-a", "reports-b"} {
		id := int64(91 + i)
		r := &storage.Role{ID: id, Account: acc, Attributes: map[string]any{"7001": acc}}
		r.Set(1061, 17)
		r.Set(Key(2004, 1022), 1)
		r.Set(Key(55099, 1), 100+int64(i))
		r.Set(Key(1022, 102001), 1)
		players[acc] = r
		u.Guilds[id] = &UnionData{ID: id, Leader: id, Name: acc, Members: map[int64]UnionMember{id: {ID: id, Account: acc}}}
	}
	if err = writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	p, _, _ := e.activityPeriod()
	now = time.Unix(p+49*3600, 0)
	actor := players["reports-a"]
	query := func(op string, args gameconfig.Row) (any, error) {
		args["activityId"] = 820
		return e.UnionAreaWarReports(shared, actor, players, op, args)
	}
	wire := map[string]any{}
	for _, op := range []string{"group_count", "member_list", "unionTopInfo", "stronghold_list_update"} {
		v, er := query(op, gameconfig.Row{})
		if er != nil {
			t.Fatalf("%s: %v", op, er)
		}
		wire[op] = v
	}
	first, _ := json.Marshal(wire["unionTopInfo"])
	players["reports-a"].Set(Key(55099, 1), 9999)
	again, err := query("unionTopInfo", gameconfig.Row{})
	if err != nil {
		t.Fatal(err)
	}
	second, _ := json.Marshal(again)
	if string(first) != string(second) {
		t.Fatal("representative snapshot changed within siege")
	}
	// Old HP/statistical totals are not assigned to an invented opponent.
	v, err := query("report", gameconfig.Row{"unionId": 91, "type": 1})
	if err != nil {
		t.Fatal(err)
	}
	if v.(map[string]any)["damageStatsSince"] != int64(0) {
		t.Fatal("invented migration origin")
	}
	state := &UnionAreaWarSceneState{Period: p, Round: 1, ServerID: 17, UnionID: 91, Target: 92}
	if err = e.territoryRecordDamage(shared, state, 91, 17, 0, 0, 1000); err != nil {
		t.Fatal(err)
	}
	state.UnionID, state.Target = 92, 91
	if err = e.territoryRecordDamage(shared, state, 92, 9, 0, 0, 1000); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"report", "report_detail"} {
		v, err = query(op, gameconfig.Row{"unionId": 91, "type": 1})
		if err != nil {
			t.Fatal(err)
		}
		row := v.(map[string]any)["infoList"].([]map[string]any)[0]
		if row["damageValue"] != int64(17) || row["hurtValue"] != int64(9) {
			t.Fatalf("direction %v", row)
		}
		wire[op] = v
	}
	if _, err = query("report", gameconfig.Row{"unionId": 999, "type": 1}); !IsRefusal(err) {
		t.Fatal("foreign guild accepted")
	}
	if _, err = query("report", gameconfig.Row{"unionId": 91, "type": 0}); !IsRefusal(err) {
		t.Fatal("invalid direction accepted")
	}
	actor.Set(Key(2004, 1022), 0)
	if _, err = query("group_count", gameconfig.Row{}); !IsRefusal(err) {
		t.Fatal("closed module accepted")
	}
	actor.Set(Key(2004, 1022), 1)
	now = time.Unix(p+7*86400+49*3600, 0)
	v, err = query("report", gameconfig.Row{"unionId": 91, "type": 1})
	if err != nil {
		t.Fatal(err)
	}
	if v.(map[string]any)["damageStatsSince"] != int64(0) {
		t.Fatal("prior week pair damage leaked")
	}
	if dir := os.Getenv("FAST_B_WIRE_DIR"); dir != "" {
		b, _ := json.MarshalIndent(wire, "", "  ")
		if err = os.WriteFile(filepath.Join(dir, "reports-wire.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
