package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestItemBatchSelectionAndAtomicRollback(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	initial := func() *storage.Role {
		r := &storage.Role{Account: "batch_test", Attributes: map[string]any{}}
		r.Set(Key(13005, 110157), 3)
		return r
	}
	index := int64(0)
	apply := func(entries []ItemUseEntry) error {
		_, err := store.Transaction("batch_test", initial, func(r *storage.Role) error { _, err := e.UseItems(r, entries); return err })
		return err
	}
	before, err := store.LoadOrCreate("batch_test", initial)
	if err != nil {
		t.Fatal(err)
	}
	if err = apply([]ItemUseEntry{{110157, 1, &index}, {110157, 1, nil}}); err == nil {
		t.Fatal("missing selection accepted")
	}
	after, err := store.LoadOrCreate("batch_test", initial)
	if err != nil {
		t.Fatal(err)
	}
	beforeJSON, _ := json.Marshal(before.Attributes)
	afterJSON, _ := json.Marshal(after.Attributes)
	if string(beforeJSON) != string(afterJSON) {
		t.Fatal("later invalid entry did not roll back earlier grant")
	}
	if err = apply([]ItemUseEntry{{110157, 2, &index}}); err != nil {
		t.Fatal(err)
	}
	after, err = store.LoadOrCreate("batch_test", initial)
	if err != nil {
		t.Fatal(err)
	}
	pack := cfg.Get("AwardPack", gameconfig.Number(cfg.Get("Item", 110157).A("effect_param")[0]))
	reward := cfg.Get("AwardItem", gameconfig.Number(pack.A("list")[0]))
	if Get(after, Key(13005, 110157)) != 1 || Get(after, Key(13005, reward.N("item"))) != reward.N("count")*2 {
		t.Fatal("selected reward/debit wrong")
	}
	badIndex := int64(len(pack.A("list")))
	if err = apply([]ItemUseEntry{{110157, 1, &badIndex}}); err == nil {
		t.Fatal("out-of-range index accepted")
	}
	if err = apply([]ItemUseEntry{{110157, 2, &index}}); err == nil {
		t.Fatal("insufficient stock accepted")
	}
}
