package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLycheeRosterExcludesLateForeignAndDeparted(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 11, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.lycheeCalendar()
	world, unions := &storage.Role{Attributes: map[string]any{}}, &storage.Role{Attributes: map[string]any{}}
	roles := []*storage.Role{}
	guild := &UnionData{ID: 10, Leader: 1, Level: 3, Created: start - 86400, Members: map[int64]UnionMember{}}
	for i := int64(1); i <= 3; i++ {
		r := &storage.Role{ID: i, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 6140), true)
		r.Set(1052, 10)
		joined := start - 86400
		if i == 2 {
			joined = start + e.Config.Constants.N("LYCHEE_SIGNUP_TIME") + 1
		}
		if i == 3 {
			r.Set(1061, 2)
		}
		roles = append(roles, r)
		guild.Members[i] = UnionMember{ID: i, Job: i, Joined: joined}
	}
	reg := &UnionRegistry{Guilds: map[int64]*UnionData{10: guild}}
	writePrivate(unions, "unions", reg)
	data, err := e.LycheeRoster(world, unions, roles[0], roles, 10)
	if err != nil {
		t.Fatal(err)
	}
	out := data.(map[string]any)
	list := out["joinMemberInfoList"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["roleId"] != int64(1) || out["unionLv"] != int64(3) {
		t.Fatal("unqualified member leaked", data)
	}
	member := guild.Members[1]
	member.Joined = start + e.Config.Constants.N("LYCHEE_SIGNUP_TIME") + 2
	guild.Members[1] = member
	writePrivate(unions, "unions", reg)
	base, er := e.LycheeBaseData(world, unions, roles[0], roles)
	if er != nil || base.HasQualification {
		t.Fatal("late rejoin retained qualification", base, er)
	}
	data, err = e.LycheeRoster(world, unions, roles[0], roles, 10)
	if err != nil || len(data.(map[string]any)["joinMemberInfoList"].([]any)) != 0 {
		t.Fatal("late rejoin leaked roster", data, err)
	}
	delete(guild.Members, 1)
	writePrivate(unions, "unions", reg)
	data, err = e.LycheeRoster(world, unions, roles[0], roles, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.(map[string]any)["joinMemberInfoList"].([]any)) != 0 {
		t.Fatal("departed member leaked")
	}
}
