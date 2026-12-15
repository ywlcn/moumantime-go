package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifeSkyDisplayBoundary(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 17, Account: "display-fixture", Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(Key(2004, 5150), true)
	_, end, _ := e.activityPeriod()
	now = time.Unix(end-120, 0)
	if _, err = e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817); err != nil {
		t.Fatal(err)
	}
	if _, err = e.JoyLifeCivilizationCommand(r, "startMeditate", 817); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(end+1, 0)
	v, err := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
	if err != nil {
		t.Fatal(err)
	}
	user := v.(map[string]any)["userData"].(map[string]any)
	if gameconfig.Number(user["practiceVal"]) != 200 {
		t.Fatal(user)
	}
	for _, op := range []string{"startMeditate", "getChangeData", "enterSecondMenu", "leaveSecondMenu"} {
		if _, err = e.JoyLifeCivilizationCommand(r, op, 817); err != nil {
			t.Fatal(op, err)
		}
	}
	now = now.Add(time.Hour)
	v, err = e.JoyLifeCivilizationCommand(r, "getChangeData", 817)
	if err != nil || gameconfig.Number(v.(map[string]any)["changeData"].(map[string]any)["practiceVal"]) != 200 {
		t.Fatal(v, err)
	}
	fresh := &storage.Role{ID: 18, Account: "new-fixture", Attributes: map[string]any{}}
	fresh.Set(1061, 1)
	fresh.Set(Key(2004, 5150), true)
	if _, err = e.JoyLifeCivilizationCommand(fresh, "getUserDataForEnterActivity", 817); !IsRefusal(err) {
		t.Fatal("late participation accepted", err)
	}
}
