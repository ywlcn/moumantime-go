package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
)

// Notices are durable outcomes of the same transaction as combat/occupation.
// Local thresholds: each kill and capture is visible; every fifth life kill
// additionally announces the actual streak. History is bounded per round.
func joyPVPAppendNotice(r *JoyLifePVPRound, now, kind, camp int64, content string, user1, user2 map[string]any) {
	r.NoticeSequence++
	n := map[string]any{"noticeTime": now, "noticeType": kind, "campId": camp, "content": content, "isRoll": true, "user1": user1, "user2": user2}
	r.Notices = append(r.Notices, JoyLifePVPNotice{Sequence: r.NoticeSequence, Data: n})
	if len(r.Notices) > 100 {
		r.Notices = r.Notices[len(r.Notices)-100:]
	}
}

type JoyLifePVPNotice struct {
	Sequence int64
	Data     map[string]any
}

func joyPVPNoticeCamp(n map[string]any) int64 {
	switch gameconfig.Number(n["noticeType"]) {
	case 10, 11, 12:
		return gameconfig.Number(n["campId"])
	}
	return 0
}

func joyPVPKillNotice(r *JoyLifePVPRound, a, b *JoyLifePVPParticipant, now int64) {
	joyPVPAppendNotice(r, now, 5, a.Camp, "0", a.PlayerData, b.PlayerData)
	if a.Kills > 0 && a.Kills%5 == 0 {
		joyPVPAppendNotice(r, now, 3, a.Camp, fmt.Sprint(a.Kills), a.PlayerData, nil)
	}
	if a.LifeKills%5 == 0 {
		joyPVPAppendNotice(r, now, 1, a.Camp, fmt.Sprint(a.LifeKills), a.PlayerData, nil)
	}
}

func joyPVPNoticeList(r *JoyLifePVPRound) []any {
	list := []any{}
	for _, n := range r.Notices {
		if joyPVPNoticeCamp(n.Data) == 0 {
			list = append(list, n.Data)
		}
	}
	return list
}

func joyPVPCampNoticeList(r *JoyLifePVPRound, camp int64) []any {
	list := []any{}
	for _, n := range r.Notices {
		if camp > 0 && joyPVPNoticeCamp(n.Data) == camp {
			list = append(list, n.Data)
		}
	}
	return list
}

// Local milestones use actual committed totals, never synthetic battle scores.
func joyPVPSeizeNotice(r *JoyLifePVPRound, p *JoyLifePVPParticipant, now, share int64) {
	if p.Seizes > 0 && p.Seizes%5 == 0 {
		joyPVPAppendNotice(r, now, 2, p.Camp, fmt.Sprint(p.Seizes), p.PlayerData, nil)
	}
	if share > 0 && p.SeizeScore/100 > (p.SeizeScore-share)/100 {
		joyPVPAppendNotice(r, now, 4, p.Camp, fmt.Sprint(p.SeizeScore), p.PlayerData, nil)
	}
}

func joyPVPHoldNotice(r *JoyLifePVPRound, land *JoyLifePVPTerritory, place, now int64) {
	if land.Owner <= 0 || land.CapturedMS <= 0 || now <= land.CapturedMS {
		return
	}
	step := (now - land.CapturedMS) / 300000
	if step > land.HoldNoticeStep {
		land.HoldNoticeStep = step
		joyPVPAppendNotice(r, now, 7, land.Owner, fmt.Sprintf("%d#%d", place, (now-land.CapturedMS)/1000), nil, nil)
	}
}

func joyPVPTimeNotice(r *JoyLifePVPRound, now, finish int64) {
	remaining := finish - now
	if remaining <= 0 || r.Ended {
		return
	}
	for _, minutes := range []int64{1, 5, 15} {
		if remaining <= minutes*60000 {
			if r.TimeNoticeMinute == 0 || minutes < r.TimeNoticeMinute {
				r.TimeNoticeMinute = minutes
				joyPVPAppendNotice(r, now, 13, 0, fmt.Sprint((remaining+59999)/60000), nil, nil)
			}
			return
		}
	}
}

func joyPVPNoticeEvents(r *JoyLifePVPRound, period, cursor int64) []JoyLifePVPEvent {
	var events []JoyLifePVPEvent
	for _, n := range r.Notices {
		if n.Sequence > cursor {
			camp := joyPVPNoticeCamp(n.Data)
			key := "notice"
			if camp != 0 {
				key = "campNotice"
			}
			events = append(events, JoyLifePVPEvent{Period: period, Round: r.Round, Camp: camp, Kind: 214185, Data: map[string]any{key: n.Data}})
		}
	}
	return events
}
