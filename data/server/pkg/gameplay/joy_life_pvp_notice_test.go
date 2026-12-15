package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyPVPNoticeBoundedAndCursor(t *testing.T) {
	r := &JoyLifePVPRound{Round: 2}
	for i := int64(1); i <= 120; i++ {
		joyPVPAppendNotice(r, i, 6, 1, "5", nil, nil)
	}
	if len(r.Notices) != 100 || r.Notices[0].Sequence != 21 {
		t.Fatal("unbounded notice history")
	}
	if len(joyPVPNoticeEvents(r, 1, 120)) != 0 {
		t.Fatal("cursor replay")
	}
	if events := joyPVPNoticeEvents(r, 1, 119); len(events) != 1 || events[0].Kind != 214185 || events[0].Round != 2 {
		t.Fatal("last event", events)
	}
	a := &JoyLifePVPParticipant{Camp: 1, LifeKills: 5, PlayerData: map[string]any{"userId": int64(1), "nickName": "actor", "serverId": int64(1)}}
	b := &JoyLifePVPParticipant{PlayerData: map[string]any{"userId": int64(2), "nickName": "target", "serverId": int64(1)}}
	joyPVPKillNotice(r, a, b, 121)
	if last := r.Notices[len(r.Notices)-1].Data; gameconfig.Number(last["noticeType"]) != 1 || last["content"] != "5" {
		t.Fatal("real streak", last)
	}
}

func TestJoyPVPNoticeCampAndTime(t *testing.T) {
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	round, _, _, finish := e.joyPVPClock()
	r := &JoyLifePVPRound{Round: round, Members: map[int64]*JoyLifePVPParticipant{}}
	for id := int64(1); id <= 2; id++ {
		r.Members[id] = &JoyLifePVPParticipant{ID: id, Camp: id, Active: true, Visible: true, Place: 5, LastMS: now.UnixMilli()}
	}
	joyPVPAppendNotice(r, now.UnixMilli(), 12, 1, "5#2", nil, nil)
	joyPVPAppendNotice(r, now.UnixMilli(), 6, 2, "5", nil, nil)
	if len(joyPVPNoticeList(r)) != 1 || len(joyPVPCampNoticeList(r, 1)) != 1 || len(joyPVPCampNoticeList(r, 2)) != 0 {
		t.Fatal("history leaked camp notice")
	}
	events := joyPVPNoticeEvents(r, start, 0)
	if events[0].Camp != 1 || events[0].Data["campNotice"] == nil {
		t.Fatal("camp event shape", events)
	}
	world := &storage.Role{Attributes: map[string]any{}}
	b := &JoyLifePVPBook{Period: start, Rounds: map[int64]*JoyLifePVPRound{round: r}}
	for _, key := range []func(int64) string{joyPVPKey, joyCivilPVPKey, joySkyPVPKey} {
		if err := writePrivate(world, key(1), b); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{1, 2} {
		pushes := []interface {
			Refresh(*storage.Role) (int, any, error)
		}{
			&JoyLifePVPPlacePush{Engine: e, Server: 1, Audience: id, Round: round, Event: events[0]},
			&JoyLifeCivilPVPPlacePush{Engine: e, Server: 1, Audience: id, Round: round, Event: events[0]},
			&JoyLifeSkyPVPPlacePush{Engine: e, Server: 1, Audience: id, Round: round, Event: events[0]},
		}
		for _, p := range pushes {
			code, _, err := p.Refresh(world)
			if err != nil || (id == 1 && code != 214185) || (id == 2 && code != 0) {
				t.Fatal("camp refresh", id, code, err)
			}
		}
	}
	land := &JoyLifePVPTerritory{Owner: 1, CapturedMS: now.UnixMilli()}
	cursor := r.NoticeSequence
	joyPVPHoldNotice(r, land, 5, now.UnixMilli()+300000)
	joyPVPHoldNotice(r, land, 5, now.UnixMilli()+300001)
	if r.NoticeSequence != cursor+1 || r.Notices[len(r.Notices)-1].Data["content"] != "5#300" {
		t.Fatal("hold duplicate")
	}
	cursor = r.NoticeSequence
	for _, minutes := range []int64{16, 15, 15, 5, 5, 1, 1, 0} {
		joyPVPTimeNotice(r, finish*1000-minutes*60000, finish*1000)
	}
	if r.NoticeSequence != cursor+3 {
		t.Fatal("countdown replay", r.NoticeSequence-cursor)
	}
}
