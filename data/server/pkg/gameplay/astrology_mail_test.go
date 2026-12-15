package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
)

func TestAstrologyMailDeliverAndClaim(t *testing.T) {
	e := buildRemainingEngine(t)
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 125), 1)
	r.Set(Key(2004, 5932), 1)
	if _, err := e.AstrologyEnter(r); err != nil {
		t.Fatal(err)
	}
	uid, err := e.DeliverMail(r, "astro-mail", 998, "[]", &Award{IDs: []int64{174002, 173901}, Counts: []int64{1, 5}})
	if err != nil || uid == 0 {
		t.Fatal(err, uid)
	}
	a, err := e.MailAction(r, "getReward", uid)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1320, 174002)) == 0 || Get(r, Key(13005, 173901)) != 5 {
		t.Fatalf("claim failed star=%d voucher=%d award=%+v", Get(r, Key(1320, 174002)), Get(r, Key(13005, 173901)), a)
	}
}
