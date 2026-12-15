package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampMilitaryState struct{ Period, Last, Remainder int64 }

// Local simulation: one reserve per minute, capped at ten times synchronized
// troop capacity. No reserves exist before initialization or cross a new round.
func (e *Engine) SixCampMilitarySync(actor *storage.Role) error {
	if err := e.sixCampSpeedEscrowSync(actor); err != nil {
		return err
	}
	if _, err := e.sixCampHuntState(actor); err != nil {
		return err
	}
	if err := e.SixCampRepairSoldierHomes(actor); err != nil {
		return err
	}
	start, _, _ := e.activityPeriod()
	st, err := readPrivate[*SixCampMilitaryState](actor, "six-camp:military")
	if err != nil {
		return err
	}
	if st == nil || st.Period != start {
		st = &SixCampMilitaryState{Period: start, Last: e.Sec()}
		actor.Set(21147, 0)
		actor.Set(2147, 0)
		actor.Set(48147, false)
		for _, row := range e.Config.Tables["SoldierType"] {
			actor.Set(Key(19147, row.N("tid")), 0)
			actor.Set(Key(31147, row.N("tid")), false)
			actor.Set(Key(32147, row.N("tid")), false)
		}
	}
	if e.Sec() < st.Last {
		return nil
	}
	kinds := e.sixCampAutoSummonKinds(actor)
	var demand int64
	for _, kind := range kinds {
		demand += Get(actor, Key(23147, kind)) - Get(actor, Key(19147, kind))
	}
	old := Get(actor, 21147)
	available := old
	if e.Sec() > st.Last {
		cap := Get(actor, 25147)
		units := min(e.Sec()-st.Last, (max(int64(0), cap)+demand)*60+60) + st.Remainder
		// A lower synchronized capacity stops accrual without deleting reserves.
		available += units / 60
		count := max(old-min(old, demand), min(max(int64(0), cap), available-min(available, demand)))
		st.Remainder = units % 60
		if count >= cap {
			st.Remainder = 0
		}
		actor.Set(21147, count)
		st.Last = e.Sec()
	}
	for _, kind := range kinds {
		n := min(available, Get(actor, Key(23147, kind))-Get(actor, Key(19147, kind)))
		actor.Set(Key(19147, kind), Get(actor, Key(19147, kind))+n)
		available -= n
	}
	if e.Sec() == st.Last {
		actor.Set(21147, max(old-min(old, demand), min(max(int64(0), Get(actor, 25147)), available)))
	}
	actor.Set(22147, st.Last)
	if err := e.sixCampConsumeAutoItems(actor, kinds); err != nil {
		return err
	}
	return writePrivate(actor, "six-camp:military", st)
}

func (e *Engine) SixCampMilitary(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampActivityID || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp activity locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	guild := u.ForRole(actor.ID)
	if guild == nil || v.EnteredUnion[actor.ID] != guild.ID || v.Entered[actor.ID] != v.Unions[guild.ID].Group {
		return nil, Deny("six camp current map entry required")
	}
	if err = e.SixCampMilitarySync(actor); err != nil {
		return nil, err
	}
	switch op {
	case "useCavalryItem":
		count := args.N("useCount")
		// The local activity config grants one reserve per actual 110193 item.
		cap := Get(actor, 25147)
		if e.sixCampHuntOpen() {
			cap = max(cap, Get(actor, 36147))
		}
		if count <= 0 || count > 9007199254740991 || count > cap-Get(actor, 21147) {
			return nil, Deny("six camp reserve item count or capacity")
		}
		if err = Spend(actor, 110193, count); err != nil {
			return nil, err
		}
		actor.Set(21147, Get(actor, 21147)+count)
	case "syncPower":
		if e.Sec() < Get(actor, 2147) {
			return nil, Deny("six camp power sync cooldown")
		}
		var total int64
		hadSnapshot := false
		for _, row := range e.Config.Tables["SoldierType"] {
			kind := row.N("tid")
			if Get(actor, Key(20147, kind)) != 0 {
				hadSnapshot = true
			}
			id := Get(actor, Key(2021, kind))
			soldier := e.Config.Get("Soldier", id)
			if soldier == nil || soldier.N("type") != kind {
				if Get(actor, Key(19147, kind)) > 0 || Get(actor, Key(37147, kind)) != 0 {
					return nil, Deny("six camp existing troops require owned soldier")
				}
				actor.Set(Key(20147, kind), 0)
				actor.Set(Key(23147, kind), 0)
				continue
			}
			// Local upper-limit formula matches the configured sqrt same-type power.
			power := max(int64(0), Get(actor, Key(55099, kind)))
			count := max(int64(1), int64(math.Sqrt(float64(power))))
			actor.Set(Key(20147, kind), id)
			actor.Set(Key(23147, kind), count)
			if e.Config.Get("SixCampTile", Get(actor, Key(44147, kind))) == nil {
				city := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
				var home int64
				for _, tile := range e.Config.Tables["SixCampTile"] {
					if tile.N("mapType") == 1 && tile.N("city") == city && (home == 0 || tile.N("tid") < home) {
						home = tile.N("tid")
					}
				}
				if home == 0 {
					return nil, Deny("six camp soldier home missing")
				}
				actor.Set(Key(44147, kind), home)
				actor.Set(Key(37147, kind), 0)
			}
			total += count
		}
		if total == 0 && !hadSnapshot {
			return nil, Deny("six camp no owned soldier")
		}
		actor.Set(15147, Get(actor, 5001))
		actor.Set(25147, total*10)
		actor.Set(2147, e.Sec()+60)
	case "summon":
		list := args.A("summonList")
		if len(list) == 0 || len(list) > len(e.Config.Tables["SoldierType"]) {
			return nil, Deny("invalid six camp summon list")
		}
		seen := map[int64]bool{}
		var total int64
		for _, item := range list {
			x, ok := item.(map[string]any)
			if !ok || len(x) != 2 {
				return nil, Deny("invalid six camp summon item")
			}
			row := gameconfig.Row(x)
			kind, n := row.N("soldierType"), row.N("count")
			if seen[kind] || n < 0 || n > 9007199254740991 || e.Config.Get("Soldier", Get(actor, Key(20147, kind))) == nil || Get(actor, Key(20147, kind)) != Get(actor, Key(2021, kind)) || Get(actor, Key(37147, kind)) != 0 || n > Get(actor, Key(23147, kind))-Get(actor, Key(19147, kind)) {
				return nil, Deny("six camp summon ownership or capacity")
			}
			seen[kind] = true
			total += n
		}
		if total <= 0 || total > Get(actor, 21147) {
			return nil, Deny("six camp insufficient reserves")
		}
		for _, item := range list {
			row := gameconfig.Row(item.(map[string]any))
			k := row.N("soldierType")
			actor.Set(Key(19147, k), Get(actor, Key(19147, k))+row.N("count"))
		}
		actor.Set(21147, Get(actor, 21147)-total)
	default:
		return nil, Deny("unsupported six camp military operation")
	}
	if err = writePrivate(shared, "six-camp:world", v); err != nil {
		return nil, err
	}
	return nil, nil
}
