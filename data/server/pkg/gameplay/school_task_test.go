package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestSchoolSummonStockFillsWhenTheSchoolOpens(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.MainlineDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110203)) != 0 {
		t.Fatal("stock before the school opens")
	}
	r.Set(Key(2004, 3101), 1)
	if err = e.MainlineDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110203)) != 30 || Get(r, Key(4005, 110203)) == 0 {
		t.Fatal("summon stock", Get(r, Key(13005, 110203)), Get(r, Key(4005, 110203)))
	}
	if err = e.MainlineDerived(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110203)) != 30 {
		t.Fatal("stock refilled twice")
	}
}

func TestSchoolMapEventsUnlockTheMohistSchool(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.MapState(r, 1406, 1); err == nil {
		t.Fatal("school event started before the school opened")
	}
	r.Set(Key(2004, 3101), 1)
	r.Set(10112, 1)
	if err = e.SchoolTaskSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(6010, 1404)) != 1 || Get(r, Key(6010, 1405)) != 1 || Get(r, Key(19010, 1405)) != 101 {
		t.Fatal("intro events", Get(r, Key(6010, 1404)), Get(r, Key(6010, 1405)), Get(r, Key(19010, 1405)))
	}
	if Get(r, Key(6010, 1406)) != 0 || Get(r, Key(6010, 2101)) != 0 {
		t.Fatal("later event appeared on the first task")
	}
	fight, err := e.SoldierEventFight(r, 1405)
	if err != nil || fight["maxCount"] == int64(0) || Get(r, Key(6010, 1405)) != 3 {
		t.Fatal("door fight", fight, err)
	}
	award, err := e.CommitSoldierEvent(r, 1405)
	if err != nil || Get(r, Key(6010, 1405)) != 4 || Get(r, Key(13005, 101000)) != 10 || len(award.IDs) != 1 {
		t.Fatal("door reward", award, err, Get(r, Key(13005, 101000)))
	}
	r.Set(10112, 9)
	if err = e.SchoolTaskSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(6010, 1406)) != 1 || Get(r, Key(21010, 1406)) != 35 || Get(r, Key(6010, 2101)) != 0 {
		t.Fatal("mohist event", Get(r, Key(6010, 1406)), Get(r, Key(21010, 1406)), Get(r, Key(6010, 2101)))
	}
	for _, next := range []int64{2, 3, 4} {
		if err = e.MapState(r, 1406, next); err != nil {
			t.Fatal(next, err)
		}
	}
	if err = e.SchoolUnlock(r, 703); err != nil {
		t.Fatal(err)
	}
	ok, err := e.Check(r, e.Config.Get("SchoolTask", 9)["need_con"], 0)
	if err != nil || !ok {
		t.Fatal("mohist level task", ok, err)
	}
}

func TestSchoolScreenUnlocksWithTheSchool(t *testing.T) {
	r := &storage.Role{Attributes: map[string]any{}}
	revealSchoolUI(r)
	if Get(r, Key(2004, 3103)) != 0 {
		t.Fatal("locked school")
	}
	r.Set(Key(2004, 3101), 1)
	revealSchoolUI(r)
	if Get(r, Key(2004, 3103)) != 1 {
		t.Fatal("open school")
	}
}

func TestSchoolTaskProgressionBaselineAndHiddenAward(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 3101), 1)
	r.Set(Key(1112, 702), true)
	r.Set(23112, 10)
	if err = e.SchoolTaskSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10112) != 1 || Get(r, 11112) != 10 || Get(r, 12112) != 0 {
		t.Fatal("initial baseline")
	}
	r.Set(12112, true)
	if _, err = e.FinishSchoolTasks(r); err == nil {
		t.Fatal("trusted client completion flag")
	}
	r.Set(23112, 15)
	for _, row := range cfg.Tables["SchoolChild"] {
		if row.N("school") == 702 {
			r.Set(Key(3112, row.N("tid")), 12)
			break
		}
	}
	out, err := e.FinishSchoolTasks(r)
	if err != nil {
		t.Fatal(err)
	}
	response := out.(map[string]any)
	if response["finishCount"] != 3 || Get(r, 10112) != 4 || Get(r, Key(13005, 110198)) != 11500 || Get(r, Key(13005, 110203)) != 30 {
		t.Fatal("batch awards", out)
	}
	for _, id := range response["award"].(*Award).IDs {
		if id == Key(13005, 110203) {
			t.Fatal("hidden award animated")
		}
	}
	if _, err = e.FinishSchoolTasks(r); err == nil {
		t.Fatal("duplicate reward")
	}
	r.Set(10112, 6)
	r.Set(11112, 0)
	r.Set(6112, 1)
	if _, err = e.FinishSchoolTasks(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10112) != 7 || Get(r, 11112) != 15 {
		t.Fatal("new counter consumed past actions")
	}
	r.Set(23112, 17)
	r.Set(Key(21112, 701), 1)
	if _, err = e.FinishSchoolTasks(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10112) != 8 || Get(r, 11112) != 1 {
		t.Fatal("graduate baseline")
	}
	r.Set(Key(21112, 701), 2)
	if _, err = e.FinishSchoolTasks(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 10112) < 9 {
		t.Fatal("story task did not advance")
	}
	// Final sentinel never restarts the task chain on login.
	if err = e.startSchoolTask(r, 3035); err != nil {
		t.Fatal(err)
	}
	if err = e.SchoolTaskSync(r); err != nil || Get(r, 10112) != 3035 {
		t.Fatal("completed chain restarted", err)
	}
}
