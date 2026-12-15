package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) RocketNoticeScope(r *storage.Role) (string, error) {
	if Get(r, Key(2004, 8034)) == 0 || Get(r, 1061) <= 0 {
		return "", Deny("rocket notice locked")
	}
	start, _, _, show := e.RocketWindow()
	if e.Sec() < start || e.Sec() >= show {
		return "", Deny("rocket notice expired")
	}
	return rocketNoticeRoom(Get(r, 1061), start), nil
}

func rocketNoticeRoom(server, period int64) string {
	return fmt.Sprintf("\x00chat/rocket/841/notice/%d/%d", server, period)
}

func rocketAppendNotice(room *storage.Role, owner, rocket, kind, sec int64) error {
	h, err := readPrivate[ChatHistory](room, "chat")
	if err != nil {
		return err
	}
	h.Sequence++
	h.Messages = append(h.Messages, ChatMessage{ID: h.Sequence, RoomID: "1005-841", SenderID: owner, SendTime: sec * 1000, ContentType: 28, Content: fmt.Sprintf("%d|%d|%d", kind, owner, rocket), ExtraParams: []any{}})
	if len(h.Messages) > 100 {
		h.Messages = h.Messages[len(h.Messages)-100:]
	}
	return writePrivate(room, "chat", h)
}

// A bounded world inventory, not a scan of player accounts. Each job locks only
// the world, owner and original-period room; request handlers use the same lock.
type RocketFlightJob struct {
	ID, Period                int64
	OwnerAccount, NoticeScope string
	Observers                 []string
}

func (e *Engine) RocketFlightJobs(world *storage.Role) ([]RocketFlightJob, error) {
	w, err := rocketWorld(world)
	if err != nil {
		return nil, err
	}
	jobs := []RocketFlightJob{}
	for _, x := range w.Launches {
		if x.Completed || e.Sec() < x.Prepare || x.TookOff && e.Sec() < x.End {
			continue
		}
		m, ok := w.Members[x.Owner]
		if !ok || m.Account == "" {
			return nil, fmt.Errorf("rocket owner missing")
		}
		j := RocketFlightJob{ID: x.ID, Period: x.Period, OwnerAccount: m.Account, NoticeScope: x.NoticeScope}
		for _, s := range x.Seats {
			if !s.NPC && s.PlayerID > 0 {
				if p, ok := w.Members[s.PlayerID]; ok {
					j.Observers = append(j.Observers, p.Account)
				}
			}
		}
		jobs = append(jobs, j)
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].ID < jobs[j].ID })
	return jobs, nil
}

// Legacy flights resolve their original-period room from the actual owner,
// never from launch.Server (which is a different client identity field).
func RocketFlightScope(job RocketFlightJob, owner *storage.Role) string {
	if job.NoticeScope != "" {
		return job.NoticeScope
	}
	return rocketNoticeRoom(Get(owner, 1061), job.Period)
}

func (e *Engine) AdvanceRocketFlight(world, owner, room *storage.Role, id int64) (bool, error) {
	w, err := rocketWorld(world)
	if err != nil {
		return false, err
	}
	x := w.Launches[id]
	if x == nil || x.Completed || e.Sec() < x.Prepare || x.TookOff && e.Sec() < x.End {
		return false, nil
	}
	if owner == nil || x.Owner != owner.ID || w.Members[x.Owner].Account != owner.Account {
		return false, fmt.Errorf("rocket flight owner changed")
	}
	scope := RocketFlightScope(RocketFlightJob{Period: x.Period, NoticeScope: x.NoticeScope}, owner)
	if room == nil || room.Account != scope {
		return false, fmt.Errorf("rocket flight room changed")
	}
	// Previously settled flights already emitted takeoff under the old rules.
	legacySettled := !x.RecoveryEnabled && x.Claimed[x.Owner]
	if !x.TookOff {
		if !legacySettled {
			if err = rocketAppendNotice(room, x.Owner, x.Rocket, 2, x.Prepare); err != nil {
				return false, err
			}
		}
		x.TookOff = true
	}
	if e.Sec() >= x.End {
		if x.RecoveryEnabled {
			if err = e.Grant(owner, NewAward(), 181002, 1); err != nil {
				return false, err
			}
			x.Recovered = true
			if err = rocketAppendNotice(room, x.Owner, x.Rocket, 3, x.End); err != nil {
				return false, err
			}
		}
		x.Completed = true
	}
	if err = writePrivate(world, "rocket-make:world:v1", w); err != nil {
		return false, err
	}
	return true, e.RocketMakeRefresh(world, owner)
}

// The same durable transition is used by the timer and owner requests, so a
// restart or a claim racing with takeoff cannot duplicate assets or notices.
func (e *Engine) RocketMakeWithNotice(world, r, room *storage.Role, op string, in RocketMakeInput) (any, error) {
	scope, err := e.RocketNoticeScope(r)
	if err != nil {
		return nil, err
	}
	if room == nil || room.Account != scope {
		return nil, Deny("rocket notice scope changed")
	}
	jobs, err := e.RocketFlightJobs(world)
	if err != nil {
		return nil, err
	}
	for _, j := range jobs {
		if j.OwnerAccount == r.Account && RocketFlightScope(j, r) == scope {
			if _, err = e.AdvanceRocketFlight(world, r, room, j.ID); err != nil {
				return nil, err
			}
		}
	}
	out, err := e.RocketMake(world, r, op, in)
	if err != nil {
		return nil, err
	}
	if op == "launch" {
		v := out.(map[string]any)["rocket"].(map[string]any)
		w, er := rocketWorld(world)
		if er != nil {
			return nil, er
		}
		x := w.Launches[gameconfig.Number(v["launchId"])]
		x.NoticeScope = scope
		x.RecoveryEnabled = true
		if err = writePrivate(world, "rocket-make:world:v1", w); err != nil {
			return nil, err
		}
		if err = rocketAppendNotice(room, r.ID, x.Rocket, 1, e.Sec()); err != nil {
			return nil, err
		}
	}
	return out, nil
}
