package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"time"
)

func (e *Engine) riftWeek(r *storage.Role, kind int64) {
	// The server day used throughout this compatibility server is UTC+8.
	week := (e.Sec() + 28800 + 3*86400) / (7 * 86400)
	key := fmt.Sprintf("rift:week:%d", kind)
	if state(r)[key] == week {
		return
	}
	state(r)[key] = week
	cleared := e.Config.Get("RiftStage", Get(r, Key(17073, kind)))
	chapter := e.Config.Get("RiftChapter", cleared.N("chapter")).N("chapter")
	limit := chapter + e.Config.Constants.N("RIFT_CHAPTER_MAX_PASS_PER_WEEK")
	var last int64
	for _, row := range e.Config.Tables["RiftStage"] {
		c := e.Config.Get("RiftChapter", row.N("chapter"))
		if c.N("type") == kind && c.N("chapter") <= limit {
			last = max(last, row.N("tid"))
		}
	}
	r.Set(Key(18073, kind), last)
}

func (e *Engine) RiftFight(r *storage.Role, id int64) (any, error) {
	if Get(r, Key(2004, 5030)) == 0 {
		return nil, Deny("rift locked")
	}
	row := e.Config.Get("RiftStage", id)
	chapter := e.Config.Get("RiftChapter", row.N("chapter"))
	if row == nil || chapter == nil {
		return nil, Deny("unknown rift stage")
	}
	kind := chapter.N("type")
	weekday := int64(time.Unix(e.Sec(), 0).In(time.FixedZone("server", 8*3600)).Weekday())
	if weekday == 0 {
		weekday = 7
	}
	open := false
	for _, v := range e.Config.Tables["RiftOpenType"] {
		for _, raw := range v.A("type") {
			if gameconfig.Number(raw) == kind {
				for _, day := range v.A("open_day") {
					if gameconfig.Number(day) == weekday {
						open = true
					}
				}
			}
		}
	}
	if !open {
		return nil, Deny("rift soldier type closed today")
	}
	last := Get(r, Key(17073, kind))
	next := int64(0)
	for _, v := range e.Config.Tables["RiftStage"] {
		if v.N("tid") > last && e.Config.Get("RiftChapter", v.N("chapter")).N("type") == kind && (next == 0 || v.N("tid") < next) {
			next = v.N("tid")
		}
	}
	if next == 0 || id != next {
		return nil, Deny("rift stage out of sequence")
	}
	e.riftWeek(r, kind)
	if id > Get(r, Key(18073, kind)) {
		return nil, Deny("rift weekly limit")
	}
	for _, con := range chapter.A("unlock_con") {
		if err := e.Require(r, con, 0); err != nil {
			return nil, err
		}
	}
	own, enemy, err := e.towerTeams(r, row, kind, true)
	if err != nil {
		return nil, err
	}
	state(r)["rift:attempt"]++
	result, err := battle.Run(e.Config, own, enemy, r.ID^id^state(r)["rift:attempt"])
	if err != nil {
		return nil, err
	}
	a := NewAward()
	if result.Win {
		if err = e.grantLists(r, a, row.A("base_award"), row.A("base_award_count")); err != nil {
			return nil, err
		}
		r.Set(Key(17073, kind), id)
		r.Set(Key(25073, kind), max(Get(r, Key(25073, kind)), id))
		final := true
		for _, v := range e.Config.Tables["RiftStage"] {
			if v.N("chapter") == chapter.N("tid") && v.N("floor") > row.N("floor") {
				final = false
				break
			}
		}
		if final {
			r.Set(Key(19073, chapter.N("tid")), 1)
		}
	}
	r.Set(Key(21073, kind), chapter.N("tid"))
	old, _ := r.Attributes[strconv.FormatInt(Key(20073, kind), 10)].(string)
	win := 0
	if result.Win {
		win = 1
	}
	records := strings.Split(strings.Trim(old, "|"), "|")
	if old == "" {
		records = nil
	}
	records = append(records, fmt.Sprintf("%d-%d-%d-%s", id, win, e.Sec(), result.ReportID))
	limit := int(e.Config.Constants.N("RIFT_RECORD_MAX_COUNT"))
	if limit > 0 && len(records) > limit {
		records = records[len(records)-limit:]
	}
	r.Set(Key(20073, kind), strings.Join(records, "|"))
	return map[string]any{"result": result, "award": a}, nil
}
