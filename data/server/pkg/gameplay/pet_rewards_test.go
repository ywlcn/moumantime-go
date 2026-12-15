package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestPetSelectionRewardAndDuplicateConversion(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	init := func() *storage.Role {
		r := &storage.Role{Account: "pet-box", Attributes: map[string]any{}}
		r.Set(Key(13005, 110152), 3)
		return r
	}
	index := int64(0)
	apply := func(entries []ItemUseEntry) error {
		_, err := s.Transaction("pet-box", init, func(r *storage.Role) error { _, err := e.UseItems(r, entries); return err })
		return err
	}
	load := func() *storage.Role {
		r, err := s.LoadOrCreate("pet-box", init)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	before, _ := json.Marshal(load())
	if err = apply([]ItemUseEntry{{110152, 1, &index}, {110152, 1, nil}}); err == nil {
		t.Fatal("invalid later choice accepted")
	}
	after, _ := json.Marshal(load())
	if string(before) != string(after) {
		t.Fatal("failed batch left pet unlocked or consumed box")
	}
	if err = apply([]ItemUseEntry{{110152, 2, &index}}); err != nil {
		t.Fatal(err)
	}
	pack := cfg.Get("AwardPack", gameconfig.Number(cfg.Get("Item", 110152).A("effect_param")[0]))
	reward := cfg.Get("AwardItem", gameconfig.Number(pack.A("list")[0]))
	id := reward.N("item")
	r := load()
	if Get(r, Key(1071, id)) != 1 || Get(r, Key(2071, id)) != 1 || Get(r, Key(13005, id)) != reward.N("count")*2-1 {
		t.Fatal("pet unlock/duplicates incorrect")
	}
	cap, err := e.petMaxStar(id)
	if err != nil {
		t.Fatal(err)
	}
	r.Set(Key(3071, id), cap)
	a := NewAward()
	if err = e.Grant(r, a, id, 2); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110239)) != 2*cfg.Get("Pet", id).N("replace_count") {
		t.Fatal("maximum star pet did not convert")
	}
	if len(a.IDs) != 1 || a.IDs[0] != Key(13005, 110239) {
		t.Fatal("converted award displayed as pet card")
	}
}
