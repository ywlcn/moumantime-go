package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSageTitleActualGrantExpiryHistoryAndRewards(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	a := NewAward()
	if err = e.Grant(r, a, 113101, 2); err != nil {
		t.Fatal(err)
	}
	duration := cfg.Get("Item", 113101).N("duration_time")
	if Get(r, Key(12003, 1)) != now.Unix()+duration*2 || Get(r, Key(13005, 113101)) != 0 {
		t.Fatal("expiry or inventory wrong")
	}
	if len(a.IDs) != 1 || a.IDs[0] != Key(13005, 113101) || a.Counts[0] != 2 {
		t.Fatal("native award encoding", a)
	}
	h, err := ReadSageTitleHistory(r)
	if err != nil || len(h.Titles[1]) != 2 || h.Titles[1][0].ActivityType != 9999 || h.Titles[1][0].GainTime != now.Unix() {
		t.Fatal("real generic acquisition history", err)
	}
	if Get(r, Key(3062, 1)) != 2 || Get(r, Key(7062, 1)) != 2 {
		t.Fatal("title counters not actual")
	}
	now = now.Add(time.Hour)
	if err = e.GrantSageTitle(r, a, 113101, 1, 122); err != nil {
		t.Fatal(err)
	}
	h, _ = ReadSageTitleHistory(r)
	if h.Titles[1][2].ActivityType != 122 {
		t.Fatal("actual explicit source lost")
	}
	if Get(r, Key(12003, 1)) != now.Add(-time.Hour).Unix()+duration*3 {
		t.Fatal("active expiry not extended")
	}
	// Legacy ownership does not invent historical title awards.
	legacy := &storage.Role{Attributes: map[string]any{}}
	legacy.Set(Key(12003, 1), now.Unix()+100)
	h, err = ReadSageTitleHistory(legacy)
	if err != nil || len(h.Titles) != 0 {
		t.Fatal("invented historical grant")
	}
	if err = e.GrantSageTitle(legacy, NewAward(), 113101, 1, 0); !IsRefusal(err) {
		t.Fatal("unknown activity source")
	}
}

func TestCreatorTitleMailCanBeSentAndClaimed(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 125), 1)
	uid, err := e.DeliverMail(r, "creator-title", 998, "[]", &Award{IDs: []int64{113601}, Counts: []int64{1}})
	if err != nil || uid == 0 {
		t.Fatal(err, uid)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	duration := cfg.Get("Item", 113601).N("duration_time")
	if Get(r, Key(12003, 20)) != now.Unix()+duration || Get(r, Key(13005, 113601)) != 0 {
		t.Fatal("creator title was not applied", Get(r, Key(12003, 20)))
	}
}

func TestSageRecordHonoursUseActualCollectionWithoutInventedRoundGate(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 931), true)
	if _, err = e.SageRecords(r, nil, "gainHonorAchieve", 2, 0, nil); !IsRefusal(err) {
		t.Fatal("missing collection accepted", err)
	}
	for _, title := range cfg.Tables["LeaderTitle"] {
		if title.N("type") == 2 && title.N("sage_record") > 0 {
			if err = e.GrantSageTitle(r, NewAward(), title.N("item"), 1, 9999); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err = e.SageRecords(r, nil, "gainHonorAchieve", 2, 0, nil); err != nil {
		t.Fatal("actual complete collection refused by unverified round gate", err)
	}
	if Get(r, Key(13005, 110220)) != 1000 {
		t.Fatal("configured honour reward")
	}
}
