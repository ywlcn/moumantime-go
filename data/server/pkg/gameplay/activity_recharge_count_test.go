package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestActivityRechargeCountMatchesParticipantRule(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	actor := &storage.Role{ID: 1, Account: "actor", Attributes: map[string]any{"1061": int64(1)}}
	for _, d := range genericActivityDefinitions() {
		actor.Set(Key(2004, d.Unlock), 1)
	}
	period, _, _ := e.activityPeriod()
	p := &ActivityProgress{Period: period, Union: 8, Joined: true, Recharge: 10}
	if err = saveActivityProgress(actor, 802, p); err != nil {
		t.Fatal(err)
	}
	scope, err := e.ActivityRechargeScope(actor)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.ApplyActivityRechargeCount(actor, scope, 2); err != nil {
		t.Fatal(err)
	}
	p, err = e.activityProgress(actor, 802)
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.genericDefinition(actor, 802)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range d.Conditions {
		if c.Type == 1 && p.Progress[c.ID] != 3 {
			t.Fatal("actor contribution omitted", p.Progress)
		}
	}
	p.Union = 9
	if err = saveActivityProgress(actor, 802, p); err != nil {
		t.Fatal(err)
	}
	if err = e.ApplyActivityRechargeCount(actor, scope, 2); !IsRefusal(err) {
		t.Fatal("changed union accepted", err)
	}
}
