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

func TestSixCampRemainingQueries(t *testing.T) {
	e := teamPveTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC) }
	w := &storage.Role{Account: "six-query-world", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{}
	unions := &UnionRegistry{Guilds: map[int64]*UnionData{}}
	for n := int64(1); n <= 2; n++ {
		acc := string(rune('a' + n))
		r := &storage.Role{ID: n, Account: acc, Attributes: map[string]any{}}
		r.Set(Key(2004, 1034), 1)
		r.Set(Key(2005, 139002), n*10)
		r.Set(Key(55099, 1), n*100)
		roles[acc] = r
		unions.Guilds[n] = &UnionData{ID: n, Name: acc, Leader: n, Members: map[int64]UnionMember{n: {ID: n, Account: acc, Job: 4}}}
	}
	if err := writePrivate(w, "unions", unions); err != nil {
		t.Fatal(err)
	}
	r := roles["b"]
	args := gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}
	if _, err := e.SixCampBase(w, r, "enter", args); err != nil {
		t.Fatal(err)
	}
	members, err := e.SixCampRoster(w, r, roles, "getMemberList", gameconfig.Row{"activityId": 812, "unionId": 1})
	if err != nil {
		t.Fatal(err)
	}
	row := members.(map[string]any)["memberList"].([]any)[0].(map[string]any)
	if row["roleId"] != int64(1) || row["score"] != int64(10) {
		t.Fatal(row)
	}
	score, err := e.SixCampRoster(w, r, roles, "unionScoreList", gameconfig.Row{"activityId": 812})
	if err != nil {
		t.Fatal(err)
	}
	list := score.(map[string]any)["unionScoreList"].([]map[string]any)
	if len(list) != 2 || list[0]["unionId"] != int64(2) || list[0]["score"] != int64(20) {
		t.Fatal(list)
	}
	if _, err = e.SixCampRoster(w, r, roles, "getMemberList", gameconfig.Row{"activityId": 812, "unionId": 999}); !IsRefusal(err) {
		t.Fatal("foreign guild accepted")
	}
	r.Set(Key(2004, 1034), 0)
	if _, err = e.SixCampRoster(w, r, roles, "unionScoreList", gameconfig.Row{"activityId": 812}); !IsRefusal(err) {
		t.Fatal("locked query accepted")
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(map[string]any{"members": members, "scores": score}, "", "  ")
		if err = os.WriteFile(filepath.Join(d, "query-wire.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
