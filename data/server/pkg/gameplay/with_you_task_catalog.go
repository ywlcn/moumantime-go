package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

//go:embed catalogs/journey_tasks.json
var journeyTaskJSON []byte

type journeyTask struct {
	ID, Source, Target, WireType int64
	Title, Extend                string
	Daily                        bool
	Normal                       ActivitySlots
	Paid                         []ActivitySlots
}
type journeyTaskActivity struct {
	ID    int64
	Tasks []journeyTask
}

var journeyTasks = func() []journeyTaskActivity {
	var c struct {
		Version    int64
		Activities []journeyTaskActivity
	}
	if err := json.Unmarshal(journeyTaskJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Activities) != 4 {
		panic("invalid journey task catalog")
	}
	for _, a := range c.Activities {
		seen := map[int64]bool{}
		for _, t := range a.Tasks {
			if seen[t.ID] || t.ID <= 0 || t.Target <= 0 || t.Source <= 0 || t.Title == "" || len(t.Normal) == 0 {
				panic("invalid journey objective")
			}
			seen[t.ID] = true
			for _, slots := range append([]ActivitySlots{t.Normal}, t.Paid...) {
				for _, slot := range slots {
					for _, p := range slot {
						if p.Item <= 0 || p.Count <= 0 {
							panic("invalid journey reward")
						}
					}
				}
			}
		}
	}
	return c.Activities
}()

func journeyTaskRows(id int64) []journeyTask {
	for _, a := range journeyTasks {
		if a.ID == id {
			return a.Tasks
		}
	}
	return nil
}

func applyJourneyTaskDefinition(d ActivityDefinition) ActivityDefinition {
	rows := journeyTaskRows(d.ID)
	if rows == nil {
		return d
	}
	if d.ID != 838 && d.ID != 855 {
		d.Conditions = nil
	} else {
		d.Conditions = append([]ActivityObjective(nil), d.Conditions...)
	}
	// The server reads its authoritative counters; WireType is presentation only.
	for _, t := range rows {
		d.Conditions = append(d.Conditions, ActivityObjective{ID: t.ID, Type: 1, Target: t.Target, Normal: t.Normal, Paid: t.Paid})
	}
	if d.ID == 867 {
		d.Master = false
	}
	return d
}

type journeyDailyLedger struct {
	Period, Day int64
	Counts      map[int64]int64
}

func journeyDailyKey(id int64) string {
	if id == 838 {
		return "with-you:daily-tasks:v1"
	}
	return fmt.Sprintf("journey:daily-tasks:%d:v1", id)
}

func (e *Engine) prepareJourneyTaskProgress(r *storage.Role, id int64, p *ActivityProgress) error {
	if id == 865 {
		state, err := readPrivate[*evergrandeBusiness](r, "evergrande:local-business:865")
		if err != nil {
			return err
		}
		value := int64(0)
		if state != nil && state.Begin == p.Period {
			value = state.Welcome
		}
		for _, task := range journeyTaskRows(id) {
			p.Progress[task.ID] = value
		}
		return nil
	}
	if id != 838 && id != 855 {
		return nil
	}
	l, err := readPrivate[*journeyDailyLedger](r, journeyDailyKey(id))
	if err != nil {
		return err
	}
	day := (e.Sec() + 28800) / 86400
	// The marker belongs to ActivityProgress too: a detail-only read may not
	// persist that object, whereas the daily ledger has already been initialized.
	if p.Progress[-id] != day {
		for _, t := range journeyTaskRows(id) {
			delete(p.Claim, objectiveKey(t.ID, 0))
			delete(p.Options, objectiveKey(t.ID, 0))
		}
		p.Progress[-id] = day
	}
	if l == nil || l.Period != p.Period || l.Day != day {
		l = &journeyDailyLedger{Period: p.Period, Day: day, Counts: map[int64]int64{}}
		for _, t := range journeyTaskRows(id) {
			delete(p.Claim, objectiveKey(t.ID, 0))
			delete(p.Options, objectiveKey(t.ID, 0))
		}
		if err := writePrivate(r, journeyDailyKey(id), l); err != nil {
			return err
		}
	}
	for _, t := range journeyTaskRows(id) {
		p.Progress[t.ID] = l.Counts[t.Source]
	}
	return nil
}

func (e *Engine) withYouTaskEvent(r *storage.Role, source, count int64) error {
	return e.journeyTaskEvent(r, 838, source, count)
}

func (e *Engine) journeyTaskEvent(r *storage.Role, id, source, count int64) error {
	p, err := e.activityProgress(r, id)
	if err != nil {
		return err
	}
	if err = e.prepareJourneyTaskProgress(r, id, p); err != nil {
		return err
	}
	l, err := readPrivate[*journeyDailyLedger](r, journeyDailyKey(id))
	if err != nil {
		return err
	}
	l.Counts[source] += count
	if err = writePrivate(r, journeyDailyKey(id), l); err != nil {
		return err
	}
	for _, t := range journeyTaskRows(id) {
		p.Progress[t.ID] = l.Counts[t.Source]
	}
	return saveActivityProgress(r, id, p)
}

func decorateJourneyTasks(d ActivityDefinition, detail map[string]any) {
	rows := journeyTaskRows(d.ID)
	if rows == nil {
		return
	}
	cc := detail["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	for _, raw := range cc["conditionConfig"].([]any) {
		row := raw.(map[string]any)
		for _, t := range rows {
			if row["conditionId"] != t.ID {
				continue
			}
			row["type"], row["title"], row["desc"], row["extendParam"] = t.WireType, t.Title, fmt.Sprintf("%s {0}", t.Title), t.Extend
			if t.Daily {
				row["refresh"] = 1
			}
		}
	}
}

func projectJourneyTaskEntitlements(r *storage.Role, d ActivityDefinition, p *ActivityProgress) {
	if d.ID != 867 {
		return
	}
	for _, task := range journeyTaskRows(d.ID) {
		typeKey := d.ID*10000 + task.WireType*10
		r.Set(Key(21063, typeKey*10), p.Tiers[task.Source])
	}
}
