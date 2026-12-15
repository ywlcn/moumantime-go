package gameplay

import "shiguang/pkg/storage"

// RocketActivity is a single original type-280 activity shared by manufacturing
// and exploration. The stage schedule below is a local live-ops rule.
const RocketActivityID int64 = 841
const RocketPioneerLimit = 30

type rocketQualification struct{ Period, Score int64 }

func (e *Engine) RocketMakeScore(r *storage.Role) (int64, error) {
	s, err := readPrivate[rocketQualification](r, "rocket-qualification:v1")
	start, _, _, _ := e.RocketWindow()
	if err != nil || s.Period != start {
		return 0, err
	}
	return s.Score, nil
}

// The manufacturing transaction records its actual cumulative honor here.
// Inventory purchases and client settings cannot produce qualification.
func (e *Engine) RocketRecordMakeScore(r *storage.Role, score int64) error {
	if err := e.RocketProject(r); err != nil {
		return err
	}
	old, err := e.RocketMakeScore(r)
	if err != nil {
		return err
	}
	if !e.RocketMaking() || score < old || score < 0 || score > 9007199254740991 {
		return Deny("invalid rocket qualification update")
	}
	start, _, _, _ := e.RocketWindow()
	return writePrivate(r, "rocket-qualification:v1", rocketQualification{start, score})
}

func (e *Engine) RocketProject(r *storage.Role) error {
	if Get(r, Key(2004, 8034)) == 0 {
		return nil
	}
	old, err := readPrivate[int64](r, "rocket-dt-period")
	if err != nil {
		return err
	}
	start, _, _, _ := e.RocketWindow()
	if old == start {
		return nil
	}
	for _, id := range []int64{2335, 3335, 12335} {
		r.Set(id, 0)
	}
	for rank := int64(2810); rank <= 2812; rank++ {
		r.Set(Key(2017, RocketActivityID*10000+rank), false)
	}
	r.Set(1335, RocketActivityID)
	return writePrivate(r, "rocket-dt-period", start)
}

func (e *Engine) RocketWindow() (start, makeEnd, exploreEnd, showEnd int64) {
	start, exploreEnd, showEnd = e.activityPeriod()
	makeEnd = start + 3*86400
	return
}

// RocketStage uses milliseconds on the wire, as RocketActivity.getStageType
// compares beginMs/endMs directly with the original client's nowMSec.
func (e *Engine) RocketStage(stage int64) map[string]any {
	start, makeEnd, exploreEnd, showEnd := e.RocketWindow()
	begin, end, kind := start, makeEnd, int64(2)
	if stage == 2 {
		begin, end = makeEnd, exploreEnd
		if e.Sec() < makeEnd {
			begin, end, kind = makeEnd, makeEnd, 0
		}
	}
	if stage == 1 && e.Sec() >= makeEnd {
		begin, end, kind = makeEnd, showEnd, 4
	}
	if stage == 2 && e.Sec() >= exploreEnd {
		begin, end, kind = exploreEnd, showEnd, 4
	}
	return map[string]any{"stage": stage, "stageType": kind, "beginMs": begin * 1000, "endMs": end * 1000}
}

func (e *Engine) RocketMaking() bool {
	start, end, _, _ := e.RocketWindow()
	return e.Sec() >= start && e.Sec() < end
}

func (e *Engine) RocketExploring() bool {
	_, begin, end, _ := e.RocketWindow()
	return e.Sec() >= begin && e.Sec() < end
}

func (e *Engine) RocketExploreCondition(r *storage.Role, kind int64) (int64, error) {
	if Get(r, Key(2004, 8034)) == 0 || !e.RocketExploring() {
		return 0, nil
	}
	s, err := readPrivate[rocketQualification](r, "rocket-explore-view:v1")
	if err != nil {
		return 0, err
	}
	start, _, _, _ := e.RocketWindow()
	if s.Period == start && (kind == 1084 && s.Score == 1 || kind == 1085 && s.Score == 2) {
		return 1, nil
	}
	return 0, nil
}
