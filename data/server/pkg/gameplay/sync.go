package gameplay

import (
	"hash/fnv"

	"shiguang/pkg/storage"
)

// roleDataStamp covers structured records such as equipment and relatives.
// Attribute writes clear DerivedStamp themselves, except wallet outputs.
func roleDataStamp(r *storage.Role) uint64 {
	var h uint64
	if r != nil {
		for key, value := range r.Data {
			sum := fnv.New64a()
			_, _ = sum.Write([]byte(key))
			_, _ = sum.Write(value)
			h ^= sum.Sum64()
		}
	}
	if h == 0 {
		return 1
	}
	return h
}

func derivedFresh(r *storage.Role) bool {
	return r != nil && r.DerivedStamp != 0 && r.DerivedStamp == roleDataStamp(r)
}

// RoleDerivedFresh reports whether combat/power caches are still valid for wallet ticks.
func RoleDerivedFresh(r *storage.Role) bool { return derivedFresh(r) }

// MarkWalletSynced records a production settle without re-running unlock scans.
func (e *Engine) MarkWalletSynced(r *storage.Role) {
	if r == nil {
		return
	}
	sec := e.Sec()
	r.SyncedRevision = r.Revision
	r.SyncedSec = sec
	r.SyncedStamp = roleDriftStamp(r)
	r.SyncValid = true
	if r.DerivedStamp != 0 {
		r.DerivedSec = sec
	}
}

func markDerived(r *storage.Role, sec int64) {
	if r == nil {
		return
	}
	r.DerivedStamp = roleDataStamp(r)
	r.DerivedSec = sec
}

func roleDriftStamp(r *storage.Role) uint64 {
	var h uint64
	for key, value := range r.Data {
		sum := fnv.New64a()
		_, _ = sum.Write([]byte(key))
		_, _ = sum.Write(value)
		h ^= sum.Sum64()
	}
	for key, value := range r.State {
		sum := fnv.New64a()
		_, _ = sum.Write([]byte(key))
		h ^= sum.Sum64() ^ uint64(value)
	}
	return h
}

// Tech and mastery nodes compare a civilization age of 1-13 with leader_age
// values such as 203. A missing seen-age makes every cell play an unlock
// animation; the recycled cell then crashes and leaves the home bars hidden.
func rememberSeenAges(r *storage.Role) {
	age := Get(r, 1007)
	if age <= 0 {
		return
	}
	if Get(r, 9012) < age {
		r.Set(9012, age)
	}
	if Get(r, 7107) < age {
		r.Set(7107, age)
	}
}

// The school screen hides its buttons, and the way back out, until map event
// 1405 is finished. Opening the school from the time gate never runs that
// event, so the visit is a map with nothing to click.
func revealSchoolUI(r *storage.Role) {
	if Get(r, Key(2004, 3101)) == 0 || Get(r, Key(2004, 3103)) != 0 {
		return
	}
	r.Set(Key(2004, 3103), 1)
}

// syncLight refreshes only derived outputs that wallet ticks need. Combat and
// power stay on DerivedStamp; module/task unlock scans wait for the next heavy Sync.
func (e *Engine) syncLight(r *storage.Role, sec int64) error {
	stamp := r.DerivedStamp
	if err := e.CombatDerived(r); err != nil {
		return err
	}
	if err := e.Derived(r); err != nil {
		return err
	}
	if err := e.PowerDerived(r); err != nil {
		return err
	}
	// Derived may rewrite leader display attrs that are not on the retain list.
	// Restore the caller's combat stamp so the next settle stays on this path.
	if stamp != 0 {
		r.DerivedStamp = stamp
		r.DerivedSec = sec
	} else if r.DerivedSec == 0 {
		r.DerivedSec = sec
	}
	r.SyncedRevision = r.Revision
	r.SyncedSec = sec
	r.SyncedStamp = roleDriftStamp(r)
	r.SyncValid = true
	return nil
}

// SyncDerived rebuilds combat/power after a mutation cleared DerivedStamp.
// Mutate used to call full Sync twice; the second unlock/daily pass doubled CPU
// on skinLevelUp/starUp spam without changing gameplay outcomes.
func (e *Engine) SyncDerived(r *storage.Role) error {
	if r == nil {
		return nil
	}
	sec := e.Sec()
	if err := e.CombatDerived(r); err != nil {
		return err
	}
	if err := e.Derived(r); err != nil {
		return err
	}
	if err := e.PowerDerived(r); err != nil {
		return err
	}
	markDerived(r, sec)
	r.SyncedRevision = r.Revision
	r.SyncedSec = sec
	r.SyncedStamp = roleDriftStamp(r)
	r.SyncValid = true
	return nil
}

// Reconcile only conditions whose semantics have been recovered; unknown rules stay locked.
func (e *Engine) Sync(r *storage.Role) error {
	sec := e.Sec()
	stamp := roleDriftStamp(r)
	// Mutate reconciles twice. The second pass is wasted when the handler did
	// not change attributes, structured data, or server metadata.
	if r.SyncValid && r.Revision == r.SyncedRevision && sec == r.SyncedSec && stamp == r.SyncedStamp {
		return nil
	}
	// Combat/power caches are warm. Gift/wallet spam must not rebuild derived
	// stats or unlock tables every request. Recompute at most every 30s so
	// ResetDaily and module unlocks still catch up for idle settlers.
	if derivedFresh(r) {
		if r.UnlockSyncedSec != 0 && sec-r.UnlockSyncedSec < 30 {
			r.SyncedRevision = r.Revision
			r.SyncedSec = sec
			r.SyncedStamp = roleDriftStamp(r)
			r.SyncValid = true
			r.DerivedSec = sec
			return nil
		}
	}
	r.SyncValid = false
	e.EnsureLocalServerOpenDay(r)
	rememberSeenAges(r)
	revealSchoolUI(r)
	if err := e.reconcileStoryTaskRewards(r); err != nil {
		return err
	}
	if err := e.reconcileInitialName(r); err != nil {
		return err
	}
	e.releaseStuckFireStory(r)
	if err := e.reconcileRiverFlood(r); err != nil {
		return err
	}
	if err := e.reconcileStarterGiant(r); err != nil {
		return err
	}
	if err := e.reconcileFarmGiant(r); err != nil {
		return err
	}
	if err := e.reconcileRiverGiant(r); err != nil {
		return err
	}
	if err := e.RechargeSync(r); err != nil {
		return err
	}
	reconcileItemTotalCost(r)
	if err := e.FireArmourEffectRefresh(r); err != nil {
		return err
	}
	if err := e.FireArmourGiantRefresh(r); err != nil {
		return err
	}
	if err := e.AstrologyProject(r); err != nil {
		return err
	}
	if err := e.WonderProject(r); err != nil {
		return err
	}
	if err := e.MajorHelperSync(r); err != nil {
		return err
	}
	if err := e.MajorKissProject(r); err != nil {
		return err
	}
	if e.rotationAllows(WonderlandActivityID) {
		if err := e.WonderlandWorshipProject(r); err != nil {
			return err
		}
	}
	if err := e.SixCampPeakSpeedRefund(r); err != nil {
		return err
	}
	if e.rotationAllows(SkyBattleActivityID) {
		if err := e.SkyBattleGuessProject(r); err != nil {
			return err
		}
		if err := e.SkyBattleWorshipProject(r); err != nil {
			return err
		}
		if err := e.SkyBattleDisplayPeriod(r); err != nil {
			return err
		}
	}
	// Settle with the previous unlock state before condition reconciliation.
	e.SyncTechExchange(r)
	for chapter, count := range e.GiantChapterCounts(r) {
		r.Set(Key(20022, chapter), count)
	}
	e.ExpireDecorations(r)
	e.RestoreChoiceEvents(r)
	e.SettleMapAppoints(r)
	if Get(r, Key(2004, 6120)) > 0 {
		id := e.Config.Constants.N("HOUSE_START_SCENE")
		if row := e.Config.Get("HouseScene", id); row != nil {
			if ok, err := e.Check(r, row["unlock_con"], 0); err == nil && ok {
				r.Set(Key(18300, id), 1)
			}
		}
	}
	e.HouseDaily(r)
	e.PetFightDaily(r)
	e.TeamPveDaily(r)
	e.BookDaily(r)
	e.PloyDaily(r)
	if err := e.EgyptSync(r); err != nil {
		return err
	}
	if err := e.InventPrepare(r); err != nil {
		return err
	}
	if err := e.RuneSync(r); err != nil {
		return err
	}
	if err := e.TreasureDaily(r); err != nil {
		return err
	}
	e.ResetDaily(r)
	e.ShopReset(r)
	e.RankDaily(r)
	e.AdDaily(r)
	e.FreeAdDaily(r)
	e.CeremonyDaily(r)
	e.PeopleAddDaily(r)
	e.SeaDaily(r)
	if Get(r, Key(2004, 162)) != 0 {
		if _, err := e.PeopleRate(r); err != nil {
			return err
		}
	}
	e.BlessSync(r)
	e.UnionPersonalDaily(r)
	e.SeasonQueryProject(r)
	if err := e.SystemRedPacketDaily(r); err != nil {
		return err
	}
	if err := e.UnionCongratulateDaily(r); err != nil {
		return err
	}
	e.MonsterDaily(r)
	e.ResearchDaily(r)
	e.TowerDaily(r)
	e.PVPDaily(r)
	if err := e.ClimbDaily(r); err != nil {
		return err
	}
	e.GreatDaily(r)
	if err := e.MarketStockCountSync(r); err != nil {
		return err
	}
	e.MarketDaily(r)
	if err := e.MateDerived(r); err != nil {
		return err
	}
	if err := e.SchoolGrowthSync(r); err != nil {
		return err
	}
	if err := e.SchoolProductionSync(r); err != nil {
		return err
	}
	if err := e.AssistDerived(r); err != nil {
		return err
	}
	if err := e.CombatDerived(r); err != nil {
		return err
	}
	if Get(r, Key(14010, 17)) > 0 && Get(r, Key(3020, 301)) > 0 && Get(r, Key(6010, 14)) == 1 {
		r.Set(Key(6010, 14), 2)
	}
	if err := e.TangMarketSync(r); err != nil {
		return err
	}
	if err := e.SongRefresh(r); err != nil {
		return err
	}
	e.reconcileGiantEquip(r)
	e.reconcileSeaCountry(r)
	if err := e.Derived(r); err != nil {
		return err
	}
	if err := e.HelperOpinionSync(r); err != nil {
		return err
	}
	if err := e.PowerDerived(r); err != nil {
		return err
	}
	if err := e.WorldDaily(r); err != nil {
		return err
	}
	unlockedNow := false
	// Unlock scans are correct but heavy. At most once per second per role is
	// enough for UI; combat/power already refreshed above when inputs changed.
	if r.UnlockSyncedSec != sec {
		modulePlans := e.Config.ModuleUnlockPlans()
		for pass := 0; pass < 4; pass++ {
			before := r.Revision
			unlockedNow = e.reconcileModulePlans(r, modulePlans) || unlockedNow
			if err := e.BowlDaily(r); err != nil {
				return err
			}
			if Get(r, Key(2004, 8006)) > 0 {
				e.HorseDaily(r)
				if err := e.HorseActivityDaily(r); err != nil {
					return err
				}
			}
			if Get(r, Key(2004, 406)) > 0 {
				r.Set(Key(28010, 1), 1)
				for _, t := range e.Config.Tables["ComTask"] {
					if t.N("lib") == 1 && Get(r, Key(27010, t.N("tid"))) == 0 {
						r.Set(Key(27010, t.N("tid")), 1)
					}
				}
			}
			if Get(r, Key(2004, 902)) > 0 {
				r.Set(Key(28010, 311), 1)
				e.PVPDaily(r)
			}
			if Get(r, Key(2004, 5030)) > 0 {
				r.Set(Key(28010, 310), 1)
				for _, t := range e.Config.Tables["ComTask"] {
					if t.N("lib") == 310 && Get(r, Key(27010, t.N("tid"))) == 0 {
						r.Set(Key(27010, t.N("tid")), 1)
					}
				}
			}
			for _, b := range e.Config.Tables["Build"] {
				id := b.N("tid")
				if Get(r, Key(3020, id)) == 0 {
					ok, err := e.Check(r, b["unlock_con"], 0)
					r.Set(Key(8020, id), err == nil && ok)
				}
			}
			chapter := Get(r, 31010) + 1
			if c := e.Config.Get("StoryChapter", chapter); c != nil {
				lib := c.N("task_lib")
				r.Set(Key(28010, lib), 1)
				for _, t := range e.Config.Tables["ComTask"] {
					if t.N("lib") != lib {
						continue
					}
					id := t.N("tid")
					if Get(r, Key(27010, id)) == 0 {
						r.Set(Key(27010, id), 1)
						kind, _ := Args(t["need_con"])
						if tt := e.Config.Get("TaskType", kind); tt != nil && tt.B("reset_count") {
							v, err := e.Value(r, t["need_con"])
							if err == nil {
								r.Set(Key(26010, id), v)
							}
						}
					}
				}
			}
			for _, t := range e.Config.Tables["ComTask"] {
				id := t.N("tid")
				if Get(r, Key(27010, id)) != 1 {
					continue
				}
				if t.N("mod") > 0 && Get(r, Key(2004, t.N("mod"))) == 0 {
					continue
				}
				ok, err := e.Check(r, t["need_con"], Get(r, Key(26010, id)))
				if err == nil && ok {
					r.Set(Key(27010, id), 2)
				}
			}
			if r.Revision == before {
				break
			}
		}
		r.UnlockSyncedSec = sec
	}
	// A module can open during the loop above. Publish its valid initial state
	// on this same login, before the native client initializes its consumers.
	if unlockedNow {
		e.PloyDaily(r)
		e.TeamPveDaily(r)
		if err := e.EgyptSync(r); err != nil {
			return err
		}
		if err := e.RuneSync(r); err != nil {
			return err
		}
		if err := e.TreasureDaily(r); err != nil {
			return err
		}
		if err := e.SchoolGrowthSync(r); err != nil {
			return err
		}
		if err := e.SchoolProductionSync(r); err != nil {
			return err
		}
		if err := e.TangMarketSync(r); err != nil {
			return err
		}
		if err := e.SongRefresh(r); err != nil {
			return err
		}
	}
	if Get(r, Key(2004, 5)) > 0 && Get(r, 1010) == 0 && Get(r, 4010) == 0 && len(e.Config.Tables["Task"]) > 0 {
		r.Set(1010, e.Config.Tables["Task"][0].N("tid"))
	}
	if t := e.Config.Get("Task", Get(r, 1010)); t != nil {
		ok, err := e.Check(r, t["need_con"], Get(r, 2010))
		r.Set(3010, err == nil && ok)
	}
	e.BlessSync(r)
	e.SyncTechExchange(r)
	if err := e.SchoolTaskSync(r); err != nil {
		return err
	}
	if err := e.GenericActivityObserve(r); err != nil {
		return err
	}
	if err := e.ChaosFundProject(r); err != nil {
		return err
	}
	// The condition loop above can unlock inventions on this same request.
	if err := e.InventPrepare(r); err != nil {
		return err
	}
	if err := e.MainlineDerived(r); err != nil {
		return err
	}
	if err := e.WarFoundationSync(r); err != nil {
		return err
	}
	if err := e.WarMovementSync(r); err != nil {
		return err
	}
	if err := e.WarAssaultSync(r); err != nil {
		return err
	}
	if err := e.WarRobberSync(r); err != nil {
		return err
	}
	if err := e.FormationSync(r); err != nil {
		return err
	}
	r.SyncedRevision = r.Revision
	r.SyncedSec = sec
	r.SyncedStamp = roleDriftStamp(r)
	r.SyncValid = true
	// Later steps only rewrite the same derived values. Keep the stamp from
	// the last real input change so the next tick can reuse combat and power.
	if r.DerivedStamp == 0 {
		markDerived(r, sec)
	} else {
		r.DerivedSec = sec
	}
	return nil
}
