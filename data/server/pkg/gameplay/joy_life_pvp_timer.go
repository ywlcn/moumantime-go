package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type JoyLifePVPTimerJob struct {
	Key                               string
	Activity, Server, Period, TimerMS int64
}

type JoyLifePVPTimerDelivery struct {
	Account  string
	Audience int64
	Event    JoyLifePVPEvent
}

// Enumerate only registered books in the fixed union world. Old periods remain
// untouched; they must never be reset as a side effect of a timer scan.
func (e *Engine) JoyLifePVPTimerJobs(world *storage.Role) ([]JoyLifePVPTimerJob, error) {
	period, _, _ := e.activityPeriod()
	jobs := []JoyLifePVPTimerJob{}
	for key := range world.Data {
		activity, prefix := int64(0), ""
		for _, candidate := range []struct {
			activity int64
			prefix   string
		}{
			{814, "joy-life:pvp:v1:"}, {816, "joy-life:civilization:816:pvp:v1:"}, {817, "joy-life:civilization:817:pvp:v1:"},
		} {
			if strings.HasPrefix(key, candidate.prefix) {
				activity, prefix = candidate.activity, candidate.prefix
				break
			}
		}
		if activity == 0 {
			continue
		}
		server, err := strconv.ParseInt(strings.TrimPrefix(key, prefix), 10, 64)
		if err != nil || server <= 0 {
			continue
		}
		book, err := readPrivate[*JoyLifePVPBook](world, key)
		if err != nil {
			return nil, err
		}
		if book == nil || book.Period != period || book.TimerMS > e.joyLifeNowMS()-5000 {
			continue
		}
		due := false
		for _, r := range book.Rounds {
			if r != nil && (!r.Ended || !r.EndNoticeSent) {
				due = true
				break
			}
		}
		if due {
			jobs = append(jobs, JoyLifePVPTimerJob{key, activity, server, period, book.TimerMS})
		}
	}
	sort.Slice(jobs, func(i, j int) bool {
		if jobs[i].TimerMS != jobs[j].TimerMS {
			return jobs[i].TimerMS < jobs[j].TimerMS
		}
		return jobs[i].Key < jobs[j].Key
	})
	if len(jobs) > 64 {
		jobs = jobs[:64]
	}
	return jobs, nil
}

func (e *Engine) AdvanceJoyLifePVPTimer(world *storage.Role, job JoyLifePVPTimerJob) ([]JoyLifePVPTimerDelivery, error) {
	period, _, _ := e.activityPeriod()
	if period != job.Period {
		return nil, nil
	}
	key := joyPVPKey(job.Server)
	if job.Activity == 816 {
		key = joyCivilPVPKey(job.Server)
	} else if job.Activity == 817 {
		key = joySkyPVPKey(job.Server)
	} else if job.Activity != 814 {
		return nil, nil
	}
	if key != job.Key {
		return nil, nil
	}
	b, err := readPrivate[*JoyLifePVPBook](world, key)
	if err != nil || b == nil {
		return nil, err
	}
	now := e.joyLifeNowMS()
	if b.Period != period || b.TimerMS > now-5000 {
		return nil, nil
	}
	cursors := map[int64]int64{}
	for n, r := range b.Rounds {
		cursors[n] = r.NoticeSequence
	}
	var mounts *JoyLifeMountWorld
	advance := e.joyPVPAdvance
	if job.Activity == 814 {
		err = e.joyPVPFinalize(b)
		if err == nil {
			mounts, err = e.joyMountWorld(world, job.Server)
		}
	} else if job.Activity == 816 {
		advance = e.joyCivilPVPAdvance
		err = e.joyCivilPVPFinalize(b)
		if err == nil {
			mounts, err = e.joyCivilMountWorld(world, job.Server)
		}
	} else {
		advance = e.joySkyPVPAdvance
		err = e.joySkyPVPFinalize(b)
		if err == nil {
			mounts, err = e.joyCivilMountWorld(world, job.Server, 817)
		}
	}
	if err != nil {
		return nil, err
	}
	round, _, _, finish := e.joyPVPClock()
	if r := b.Rounds[round]; r != nil && !r.Ended {
		if err = advance(r, mounts, now); err != nil {
			return nil, err
		}
		joyPVPTimeNotice(r, now, finish*1000)
	}
	deliveries := []JoyLifePVPTimerDelivery{}
	numbers := make([]int64, 0, len(b.Rounds))
	for n := range b.Rounds {
		numbers = append(numbers, n)
	}
	sort.Slice(numbers, func(i, j int) bool { return numbers[i] < numbers[j] })
	for _, n := range numbers {
		r := b.Rounds[n]
		events := joyPVPNoticeEvents(r, b.Period, cursors[n])
		if n == round && r.NoticeSequence != cursors[n] {
			events = append(events, JoyLifePVPEvent{Period: b.Period, Round: n, Kind: 214189})
		}
		if n == round && !r.Ended {
			places := map[int64]bool{}
			for _, member := range r.Members {
				if member.Place >= 5 && joyPVPVisible(member, now) {
					places[member.Place] = true
				}
			}
			for place := int64(5); place <= 18; place++ {
				if places[place] {
					events = append(events, JoyLifePVPEvent{Period: b.Period, Round: n, Place: place, Kind: 214186})
				}
			}
		}
		if r.Ended && !r.EndNoticeSent {
			r.EndNoticeSent = true
			events = append(events, JoyLifePVPEvent{Period: b.Period, Round: n, Kind: 214179})
		}
		ids := make([]int64, 0, len(r.Members))
		for id := range r.Members {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, event := range events {
			for _, id := range ids {
				p, member := r.Members[id], mounts.Members[id]
				if member == nil || member.Account == "" || member.ID != id || !p.Active || (event.Camp != 0 && event.Camp != p.Camp) {
					continue
				}
				if event.Kind != 214179 && (n != round || !joyPVPVisible(p, now)) {
					continue
				}
				if event.Kind == 214186 && p.Place != event.Place {
					continue
				}
				deliveries = append(deliveries, JoyLifePVPTimerDelivery{member.Account, id, event})
			}
		}
	}
	b.TimerMS = now
	return deliveries, writePrivate(world, key, b)
}

// End messages can close the previous day's view, but must not close a newly
// entered current round or replay an already-read summary.
func joyPVPEndPush(b *JoyLifePVPBook, event JoyLifePVPEvent, audience, current int64) (int, any, error) {
	if b.Period != event.Period || event.Round > current || event.Round < current-1 {
		return 0, nil, nil
	}
	r := b.Rounds[event.Round]
	if r == nil || !r.Ended || r.Members[audience] == nil || b.Read[audience] >= event.Round {
		return 0, nil, nil
	}
	if event.Round != current {
		if active := b.Rounds[current]; active != nil && active.Members[audience] != nil && active.Members[audience].Active {
			return 0, nil, nil
		}
	}
	return 214179, map[string]any{"activityData": map[string]any{"showEnd": true}}, nil
}
