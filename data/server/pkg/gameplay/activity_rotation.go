package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"sync"
)

// Weekly rotation is opt-in. Production sets Engine.RotateActivities.
// Unit engines leave it false, so fixtures still see every unlocked activity.
const weeklyOpenActivityCount = 10

const (
	rotationGreatNation int64 = -1
	rotationBowl        int64 = -2
	rotationHorse       int64 = -3
)

var (
	rotationOnce     sync.Once
	rotationPool     []int64
	permanentFundIDs map[int64]bool
)

func loadActivityRotation() {
	permanentFundIDs = map[int64]bool{}
	closed := ProductionActivityClosures()
	seen := map[int64]bool{}
	var ids []int64
	add := func(id int64) {
		if id == 0 || seen[id] || permanentFundIDs[id] || closed[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	for _, d := range activityCatalog() {
		if d.Type == 105 {
			permanentFundIDs[d.ID] = true
			continue
		}
		if d.Publish {
			add(d.ID)
		}
	}
	for _, id := range []int64{
		ChaosJourneyActivityID,
		SkyBattleActivityID,
		JoyLifeActivityID,
		JoyLifeCivilizationActivityID,
		JoyLifeCivilizationAgainActivityID,
		YanFireActivityID,
		SixCampPeakActivityID,
		PetFightActivityID,
		TeamWestLandActivityID,
		FreeAdGiftID,
		FreeAdWatchID,
		InviteActivityID,
		FirstRechargeActivityID,
		rotationGreatNation,
		rotationBowl,
		rotationHorse,
	} {
		add(id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rotationPool = ids
}

func activityRotationPool() []int64 {
	rotationOnce.Do(loadActivityRotation)
	return rotationPool
}

// Great nation, the treasure bowl, and the horse race use a new id every week.
// The rotation remembers the family, not that week's number.
func activityRotationKey(id int64) int64 {
	switch {
	case id >= 26000 && id < 100000:
		return rotationGreatNation
	case id >= 100000 && id < 200000:
		return rotationBowl
	case id >= 200000 && id < 300000:
		return rotationHorse
	default:
		return id
	}
}

func (e *Engine) weekRotation() map[int64]bool {
	rotationOnce.Do(loadActivityRotation)
	open := map[int64]bool{}
	pool := rotationPool
	n := int64(len(pool))
	if e == nil || n == 0 {
		return open
	}
	start, _, _ := e.activityPeriod()
	week := start / (7 * 86400)
	if week < 0 {
		week = -week
	}
	window := int64(weeklyOpenActivityCount)
	if window > n {
		window = n
	}
	offset := (week * window) % n
	for i := int64(0); i < window; i++ {
		open[pool[(offset+i)%n]] = true
	}
	return open
}

func (e *Engine) activityShown(id int64) bool {
	if e.ActivityClosed(id) {
		return false
	}
	if e == nil || !e.RotateActivities {
		return true
	}
	rotationOnce.Do(loadActivityRotation)
	key := activityRotationKey(id)
	if permanentFundIDs[key] {
		return true
	}
	return e.weekRotation()[key]
}

// rotationAllows reports whether this process should still simulate id.
// Engines that do not opt into the weekly cap keep the previous behavior.
func (e *Engine) rotationAllows(id int64) bool {
	if e == nil || !e.RotateActivities {
		return true
	}
	return e.activityShown(id)
}

// ActivityRotationOpen is the timer-facing form of the weekly cap.
func (e *Engine) ActivityRotationOpen(id int64) bool { return e.rotationAllows(id) }

func (e *Engine) observeShown(r *storage.Role, id int64, fn func(*Engine, *storage.Role) error) error {
	if !e.rotationAllows(id) {
		return nil
	}
	return fn(e, r)
}
