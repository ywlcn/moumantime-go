package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestUnlockedClientModulesHaveValidInitialRows(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	for _, id := range []int64{5007, 157} {
		r.Set(Key(2004, id), true)
	}
	if err = e.MainlineDerived(r); err != nil {
		t.Fatal(err)
	}
	if cfg.Get("ResRushType", Get(r, 8129)) == nil || Get(r, 7095) != 1 || Get(r, 13129) != 0 {
		t.Fatal("invalid initial client rows or activated event")
	}
	r.Set(7095, 2)
	r.Set(13129, true)
	if err = e.MainlineDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 7095) != 2 || Get(r, 13129) != 1 {
		t.Fatal("initialization overwrote existing state")
	}
}
