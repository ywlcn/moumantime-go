package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestRoleRenameAndStoryCompletion(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{"7001": "本地族长", "28001": "zh_cn"}}
	r.Set(Key(13005, 110063), 1)
	for _, name := range []string{"a", "前 后 名 太 长", " 测试", "测试\n名", "测\u200d试", "本地族长"} {
		if err = e.Rename(r, name); err == nil {
			t.Fatal("invalid name accepted", name)
		}
	}
	if Get(r, Key(13005, 110063)) != 1 {
		t.Fatal("refusal charged rename card")
	}
	if err = e.Rename(r, "新族长"); err != nil {
		t.Fatal(err)
	}
	if r.Attributes["7001"] != "新族长" || Get(r, Key(13005, 110063)) != 0 {
		t.Fatal("rename not applied")
	}
	if err = e.Rename(r, "另族长"); err == nil {
		t.Fatal("rename without card")
	}
	if _, err = e.FinishTimeTask(r, 2); err == nil {
		t.Fatal("incomplete story accepted")
	}
	for _, pair := range [][2]int64{{100027, 1000}, {100028, 1000}, {100026, 300}} {
		r.Set(Key(13005, pair[0]), pair[1])
	}
	if _, err = e.FinishTimeTask(r, 2); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(6011, 2)) != 1 || Get(r, Key(5011, 2)) != 4 {
		t.Fatal("story state missing")
	}
	if a, err := e.FinishTimeTask(r, 2); err != nil || len(a.IDs) != 0 {
		t.Fatal("story replay", err)
	}
	if err = e.StartAd(r, 0); err != nil {
		t.Fatal(err)
	}
	if state(r)["ad:sequence"] != 1 || Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("ad start manufactured reward")
	}
}

func TestRiverFloodRecedesAfterLostTask(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	stuck := func() *storage.Role {
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(5001, 1)
		r.Set(1007, 2)
		r.Set(Key(11010, 2044), 1)
		r.Set(Key(11010, 2025), 1)
		r.Set(Key(6010, 101), 1)
		r.Set(Key(6010, 103), 1)
		for _, pair := range [][2]int64{{100027, 1000}, {100028, 1000}, {100026, 300}} {
			r.Set(Key(13005, pair[0]), pair[1])
		}
		return r
	}
	r := stuck()
	if err = e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 2014) != 1 || Get(r, Key(5011, 2)) != 4 || Get(r, Key(6010, 101)) != 4 || Get(r, Key(6010, 103)) != 4 {
		t.Fatal("lost river task left the flood up")
	}
	for _, item := range []int64{100027, 100028, 100026} {
		if Get(r, Key(13005, item)) != map[int64]int64{100027: 1000, 100028: 1000, 100026: 300}[item] {
			t.Fatal("flood retirement changed materials")
		}
	}
	waiting := stuck()
	waiting.Set(Key(11010, 2025), 0)
	if err = e.reconcileRiverFlood(waiting); err != nil || Get(waiting, 2014) != 0 || Get(waiting, Key(6010, 103)) != 1 {
		t.Fatal("river guide still pending was cleared", err)
	}
	playing := stuck()
	playing.Set(Key(5011, 2), 1)
	if err = e.reconcileRiverFlood(playing); err != nil || Get(playing, Key(6010, 103)) != 1 {
		t.Fatal("live river task was closed", err)
	}
	done := &storage.Role{Attributes: map[string]any{}}
	done.Set(2014, true)
	done.Set(Key(6010, 100), 2)
	done.Set(Key(13005, 100027), 7)
	if err = e.reconcileRiverFlood(done); err != nil || Get(done, Key(6010, 100)) != 4 || Get(done, Key(13005, 100027)) != 7 {
		t.Fatal("finished minigame left the water sprite", err)
	}
	later := &storage.Role{Attributes: map[string]any{}}
	later.Set(1007, 3)
	later.Set(Key(6010, 103), 1)
	if err = e.reconcileRiverFlood(later); err != nil || Get(later, Key(6010, 103)) != 4 || Get(later, 2014) != 1 {
		t.Fatal("later age kept the flood", err)
	}
}
