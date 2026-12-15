package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestDualCostType13Mode1(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(5001, 100)
	r.Set(Key(3020, 609), 1)
	r.Set(Key(2020, 609), 1)
	r.Set(Key(13005, 110005), 100000)
	r.Set(Key(13005, 100016), 0)
	r.Set(Key(13005, 100031), 0)
	r.Set(Key(13005, 101000), 100000000000)
	cost, err := e.BuildOneKey(r, 609, 1, 1, false)
	if err != nil || Get(r, Key(2020, 609)) != 2 {
		t.Fatalf("mode1: %v cost=%+v lv=%d", err, cost, Get(r, Key(2020, 609)))
	}
	if cost["101000"] <= 0 {
		t.Fatalf("expected gold exchange cost %+v", cost)
	}
}

func TestDualCostType13Mode2(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(5001, 100)
	r.Set(Key(3020, 609), 1)
	r.Set(Key(2020, 609), 1)
	r.Set(Key(13005, 110005), 100000)
	r.Set(Key(13005, 100016), 0)
	r.Set(Key(13005, 100031), 0)
	for _, bid := range []int64{411, 419} {
		r.Set(Key(3020, bid), 1)
		r.Set(Key(2020, bid), 10)
		r.Set(Key(4020, bid), 100)
	}
	r.Set(Key(13005, 110178), 50000000)
	cost, err := e.BuildOneKey(r, 609, 1, 2, false)
	if err != nil || Get(r, Key(2020, 609)) != 2 {
		t.Fatalf("mode2: %v cost=%+v lv=%d cards=%d", err, cost, Get(r, Key(2020, 609)), Get(r, Key(13005, 110178)))
	}
	if cost["110178"] <= 0 {
		t.Fatalf("expected work-card cost %+v", cost)
	}
}

func TestAssistNameActiveLearnGate(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 149), 1)
	r.Set(1093, 1)
	r.Set(28093, 100)
	var tid int64
	for _, name := range cfg.Tables["AssistName"] {
		if len(name.A("suits")) == 0 {
			continue
		}
		suit := cfg.Get("AssistSuit", gameconfig.Number(name.A("suits")[0]))
		if suit != nil && suit.N("type") == 1 {
			tid = name.N("tid")
			break
		}
	}
	if tid == 0 {
		t.Fatal("no type-1 suit name")
	}
	if _, err := e.Assist(r, "nameActive", tid, nil, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(30093, tid)) != 1 {
		t.Fatal("name not activated")
	}
	r.Set(Key(31093, tid), 1)
	if _, err := e.Assist(r, "nameActive", tid, nil, false); err != nil {
		t.Fatal("stale FirstMeet flag should clear", err)
	}
	if Get(r, Key(31093, tid)) != 0 {
		t.Fatal("NameCanUnlock not cleared")
	}
	other := int64(0)
	for _, name := range cfg.Tables["AssistName"] {
		id := name.N("tid")
		if id == tid || len(name.A("suits")) == 0 {
			continue
		}
		suit := cfg.Get("AssistSuit", gameconfig.Number(name.A("suits")[0]))
		if suit != nil && suit.N("type") == 1 {
			other = id
			break
		}
	}
	if other == 0 {
		t.Fatal("no second type-1 name")
	}
	r.Set(Key(31093, other), 1)
	r.Set(28093, 100)
	if _, err := e.Assist(r, "nameActive", 0, nil, false); err != nil {
		t.Fatal("batch nameActive", err)
	}
	if Get(r, Key(30093, other)) != 1 || Get(r, Key(31093, other)) != 0 {
		t.Fatal("batch did not unlock", Get(r, Key(30093, other)), Get(r, Key(31093, other)))
	}
}
