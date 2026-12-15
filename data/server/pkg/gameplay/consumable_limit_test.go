package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUseItemAllowsStackAboveOneThousand(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792580000, 0) }}
	r := &storage.Role{ID: 10000000021, Account: "acc:batch", Attributes: map[string]any{}}
	r.Set(Key(13005, 110018), 5000)
	award, err := e.UseItem(r, 110018, 5000, nil, nil)
	if err != nil || Get(r, Key(13005, 110018)) != 0 || Get(r, Key(13005, 100011)) != 5000*1000 || award == nil {
		t.Fatalf("stack use %v %v %d", err, award, Get(r, Key(13005, 100011)))
	}
	r.Set(Key(13005, 110018), 1)
	if _, err = e.UseItem(r, 110018, 1000001, nil, nil); err == nil {
		t.Fatal("accepted an unbounded stack")
	}
}
