package gameplay

import (
	"testing"
	"time"
)

func TestUnionHonorTransferKeepsOneCelebrationLock(t *testing.T) {
	e := unionMetadataEngine(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	shared, roles, _ := unionMetadataFixture(e)
	actor := roles["union-meta-1"]
	actor.Set(Key(2004, 6111), 1)
	if err := e.RecordUnionHonor(shared, roles, "first-celebration", 101, 25000, 0); err != nil {
		t.Fatal(err)
	}
	u, err := ReadUnions(shared)
	if err != nil {
		t.Fatal(err)
	}
	membership := u.Guilds[101].Members[actor.ID]
	delete(u.Guilds[101].Members, actor.ID)
	u.Guilds[102].Members[actor.ID] = membership
	if err = writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	if err = e.RecordUnionHonor(shared, roles, "second-celebration", 102, 25000, 0); err != nil {
		t.Fatal(err)
	}
	h, err := e.honorLedger(shared)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.Celebrations[102].Members[actor.ID]; ok {
		t.Fatal("transferred player acquired a second active member lock")
	}
	if !honorIsMember(h.Celebrations[101], actor) {
		t.Fatal("original lock lost")
	}
	push, err := e.UnionHonorCelebrationPush(shared, actor)
	if err != nil || push.(map[string]any)["lockUnionId"] != int64(101) {
		t.Fatal(push, err)
	}
	if _, err = e.UnionHonorAction(shared, actor, "redEnvelopeBuy", 0, 127010, 0, 0, 0, nil); !IsRefusal(err) {
		t.Fatal("second celebration member purchase allowed", err)
	}
	now = now.Add(25 * time.Hour)
	if err = e.RecordUnionHonor(shared, roles, "next-stage-after-expiry", 102, 45000, 0); err != nil {
		t.Fatal(err)
	}
	h, err = e.honorLedger(shared)
	if err != nil {
		t.Fatal(err)
	}
	if !honorIsMember(h.Celebrations[102], actor) {
		t.Fatal("expired old lock prevented new stage member")
	}
	push, err = e.UnionHonorCelebrationPush(shared, actor)
	if err != nil || push.(map[string]any)["lockUnionId"] != int64(102) {
		t.Fatal(push, err)
	}
}
