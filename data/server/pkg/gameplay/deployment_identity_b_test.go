package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestDeploymentIdentityActivityGroupAndHorse(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := serveridentity.New(7, 23, []int64{7, 41, 51})
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Identity: identity, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	r := &storage.Role{ID: 123456, Attributes: map[string]any{}}
	r.Set(1061, 41)
	r.Set(5001, 10)
	r.Set(1052, 42)
	r.Set(2052, "cross server union")
	r.Set(1051, 1)
	for _, d := range genericActivityDefinitions() {
		r.Set(Key(2004, d.Unlock), 1)
	}
	if err = e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	out, err := e.GenericActivityQuery(r, []*storage.Role{r}, 802, "getGroupInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	group := out.(map[string]any)
	if group["groupId"] != int64(23) || !reflect.DeepEqual(group["serverList"], []int64{7, 41, 51}) {
		t.Fatal(group)
	}
	if group["unionInfoList"].([]any)[0].(map[string]any)["serverId"] != int64(41) {
		t.Fatal("participant server was replaced", group)
	}
	r.Set(Key(2004, 8006), 1)
	match, err := e.HorseNew(r, 0)
	if err != nil {
		t.Fatal(err)
	}
	if match.Players[0].ServerID != 41 {
		t.Fatal("real role origin lost", match.Players[0])
	}
	for _, p := range match.Players[1:] {
		if p.ServerID != 7 {
			t.Fatal("bot deployment mismatch", p)
		}
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	again, err := e.HorseNew(&restored, 0)
	if err != nil || again.Players[0].ServerID != 41 {
		t.Fatal("match restart origin", again, err)
	}
	fresh := &storage.Role{ID: 123457, Attributes: map[string]any{}}
	fresh.Set(Key(2004, 8006), 1)
	fallback, err := e.HorseNew(fresh, 0)
	if err != nil || fallback.Players[0].ServerID != 7 {
		t.Fatal("missing origin fallback", fallback, err)
	}
	creator := &storage.Role{ID: 98765, Account: "identity-union-creator", Attributes: map[string]any{}}
	creator.Set(1061, 41)
	creator.Set(5015, 1)
	creator.Set(Key(2004, 116), 1)
	creator.Set(Key(13005, 101000), cfg.Constants.N("CREATE_UNION_COST"))
	shared := &storage.Role{ID: 99998, Account: "identity-unions", Attributes: map[string]any{}}
	var flag int64
	for _, f := range cfg.Tables["UnionFlag"] {
		if f.N("limit_lv") == 0 && f.N("item") == 0 {
			flag = f.N("tid")
			break
		}
	}
	if _, err = e.UnionCommand(shared, map[string]*storage.Role{creator.Account: creator}, creator, "create", map[string]any{"name": "身份测试", "declare": "测试", "flag": flag}); err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(shared)
	var reopened storage.Role
	if err = json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	unions, err := ReadUnions(&reopened)
	if err != nil {
		t.Fatal(err)
	}
	g := unions.ForRole(creator.ID)
	if g == nil || g.ServerID != 41 || e.UnionSummary(g, creator.ID)["serverId"] != int64(41) {
		t.Fatal("created union origin not durable", g)
	}
	old := &UnionData{ID: 1000001, Level: 1}
	if e.UnionServerID(old) != 7 || e.UnionSummary(old, 0)["serverName"] != e.Identity.ServerName() {
		t.Fatal("old world guessed origin from union ID")
	}
}
