package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionTransferApprovalCancelExpiryAndCooldown(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	shared := &storage.Role{Account: "shared", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{"shared": shared}
	for _, a := range []string{"first", "second", "member"} {
		roles[a] = &storage.Role{Account: a, ID: int64(len(roles)), Attributes: map[string]any{}}
		roles[a].Set(Key(2004, 116), 1)
	}
	first, second, member := roles["first"], roles["second"], roles["member"]
	u := &UnionRegistry{NextID: 102, Guilds: map[int64]*UnionData{
		101: {ID: 101, Level: 1, Leader: first.ID, Members: map[int64]UnionMember{first.ID: {ID: first.ID, Account: first.Account, Job: 1}, member.ID: {ID: member.ID, Account: member.Account, Job: 4}}},
		102: {ID: 102, Level: 1, Leader: second.ID, Members: map[int64]UnionMember{second.ID: {ID: second.ID, Account: second.Account, Job: 1}}},
	}}
	for _, r := range []*storage.Role{first, second, member} {
		e.projectUnion(r, u.ForRole(r.ID))
	}
	if err := writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	call := func(r *storage.Role, op string, args map[string]any, ok bool) {
		t.Helper()
		_, err := e.UnionCommand(shared, roles, r, op, args)
		if (err == nil) != ok {
			t.Fatalf("%s: %v", op, err)
		}
	}
	target := map[string]any{"unionId": int64(102)}
	call(first, "transfer", target, false)
	call(member, "confirmTransfer", target, false)
	call(member, "transfer", target, true)
	call(member, "transfer", target, false)
	call(member, "cancelTransfer", target, true)
	call(member, "transfer", target, true)
	call(second, "agreeJoin", map[string]any{"roleId": member.ID}, true)
	if Get(member, 1052) != 101 || Get(member, 39051) != now.Unix()+7200 {
		t.Fatal("approval moved member or omitted expiry")
	}
	now = now.Add(7201 * time.Second)
	call(member, "confirmTransfer", target, false)
	call(member, "transfer", target, true)
	call(second, "agreeJoin", map[string]any{"roleId": member.ID}, true)
	call(member, "confirmTransfer", target, true)
	loaded, err := ReadUnions(shared)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ForRole(member.ID).ID != 102 || len(loaded.Guilds[101].Members) != 1 || Get(member, 1052) != 102 || Get(member, 38051) != now.Unix() || Get(member, 39051) != 0 {
		t.Fatal("transfer state not atomic")
	}
	call(member, "confirmTransfer", target, false)
	call(member, "transfer", map[string]any{"unionId": int64(101)}, false)
	now = now.Add(7 * 24 * time.Hour)
	loaded.Guilds[101].RandomJoin = true
	if err := writePrivate(shared, "unions", loaded); err != nil {
		t.Fatal(err)
	}
	call(member, "transfer", map[string]any{"unionId": int64(101)}, true)
	if Get(member, 1052) != 101 {
		t.Fatal("automatic transfer failed")
	}
}
