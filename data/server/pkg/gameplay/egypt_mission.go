package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const egyptMissionMoveKey = "egypt:mission:movement"
const egyptMissionFightKey = "egypt:mission:fight"

type egyptMissionMove struct {
	Target, Near int64
	Auto         bool
}
type egyptMissionFight struct {
	Target, Near        int64
	My, Enemy           []EgyptMissionUnit
	MyPower, EnemyPower int64
	Won                 bool
	Auto                bool
}
type egyptMissionResult struct {
	Target, At          int64
	Won                 bool
	MyPower, EnemyPower int64
	Losses              map[int64]int64
}

func (e *Engine) EgyptMissionSync(r *storage.Role) error {
	if err := e.EgyptPyramidSync(r); err != nil {
		return err
	}
	if Get(r, Key(2004, 2048)) == 0 {
		return nil
	}
	if Get(r, 1120) == 0 {
		chapter := e.Config.Get("EgyptMissionChapter", 1)
		if chapter == nil {
			return Deny("Egypt mission configuration unavailable")
		}
		r.Set(1120, 1)
		r.Set(5120, chapter.N("init_tile"))
		r.Set(Key(2120, chapter.N("init_tile")), true)
	}
	return e.egyptMissionAutoSync(r)
}

func (e *Engine) requireEgyptMission(r *storage.Role) error {
	if Get(r, Key(2004, 2048)) == 0 {
		return Deny("Egypt mission locked")
	}
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	return e.EgyptMissionSync(r)
}

func (e *Engine) MoveEgyptMission(r *storage.Role, target, near int64) error {
	if err := e.requireEgyptMission(r); err != nil {
		return err
	}
	if Get(r, 6120) > 0 || Get(r, 8120) > 0 {
		return Deny("Egypt team is already moving or fighting")
	}
	tile := e.Config.Get("EgyptMissionTile", target)
	if tile == nil || e.egyptTileChapter(target) != Get(r, 1120) {
		return Deny("Egypt target outside current chapter")
	}
	if Get(r, Key(2120, target)) > 0 {
		if near != target {
			return Deny("invalid Egypt owned destination")
		}
	} else {
		if tile.N("type") != 1 {
			units, err := e.egyptMissionMyUnits(r)
			if err != nil {
				return err
			}
			if len(units) == 0 {
				return Deny("Egypt mission needs recruited soldiers")
			}
		}
		if Get(r, Key(2120, near)) == 0 || !e.EgyptMissionNear(target, near) {
			return Deny("Egypt target is not adjacent to an owned tile")
		}
		area := e.Config.Get("EgyptMissionArea", tile.N("area"))
		if area.N("chapter") == 1 {
			var prev int64
			for _, row := range e.Config.Tables["EgyptMissionArea"] {
				id := row.N("tid")
				if row.N("chapter") == 1 && id < area.N("tid") && id > prev {
					prev = id
				}
			}
			if prev > 0 && Get(r, Key(3120, prev)) == 0 {
				return Deny("Egypt previous area incomplete")
			}
		}
	}
	if err := writePrivate(r, egyptMissionMoveKey, egyptMissionMove{Target: target, Near: near, Auto: Get(r, 18120) > 0}); err != nil {
		return err
	}
	r.Set(6120, target)
	r.Set(7120, e.Sec())
	r.Set(17120, near)
	return nil
}

func (e *Engine) ArriveEgyptMission(r *storage.Role) error {
	if err := e.requireEgyptMission(r); err != nil {
		return err
	}
	target := Get(r, 6120)
	if target == 0 {
		return nil
	}
	if e.Sec() < Get(r, 7120)+e.Config.Constants.N("EGYPT_MISSION_MOVE_TIME") {
		return Deny("Egypt team has not arrived")
	}
	move, err := readPrivate[*egyptMissionMove](r, egyptMissionMoveKey)
	if err != nil {
		return err
	}
	if move == nil || move.Target != target {
		return Deny("Egypt movement state missing")
	}
	tile := e.Config.Get("EgyptMissionTile", target)
	if tile == nil {
		return Deny("Egypt movement target missing")
	}
	r.Set(6120, 0)
	r.Set(7120, 0)
	r.Set(5120, target)
	if Get(r, Key(2120, target)) > 0 {
		delete(r.Data, egyptMissionMoveKey)
		return nil
	}
	if tile.N("type") == 1 {
		if err = e.egyptMissionWonTile(r, target, move.Auto); err != nil {
			return err
		}
		delete(r.Data, egyptMissionMoveKey)
		return e.EgyptSync(r)
	}
	my, err := e.egyptMissionMyUnits(r)
	if err != nil {
		return err
	}
	if len(my) == 0 {
		return Deny("Egypt mission needs recruited soldiers")
	}
	enemy, err := e.egyptMissionEnemyUnits(target)
	if err != nil {
		return err
	}
	mine, err := e.EgyptMissionPower(my, enemy, 1)
	if err != nil {
		return err
	}
	morale, err := e.egyptMissionMorale(r, target)
	if err != nil {
		return err
	}
	theirs, err := e.EgyptMissionPower(enemy, my, morale)
	if err != nil {
		return err
	}
	fight := egyptMissionFight{Target: target, Near: move.Near, My: my, Enemy: enemy, MyPower: mine, EnemyPower: theirs, Won: mine >= theirs, Auto: move.Auto}
	if err = writePrivate(r, egyptMissionFightKey, fight); err != nil {
		return err
	}
	delete(r.Data, egyptMissionMoveKey)
	for _, unit := range my {
		r.Set(Key(14120, unit.Type), unit.Count)
	}
	r.Set(8120, target)
	r.Set(9120, e.Sec()+e.Config.Constants.N("EGYPT_MISSION_FIGHT_CD_TIME"))
	return nil
}

// Original server combat was unavailable. The local deterministic result uses
// the exact original client power/counter/morale arithmetic and real casualties.
func (e *Engine) FinishEgyptMissionFight(r *storage.Role) error {
	if err := e.requireEgyptMission(r); err != nil {
		return err
	}
	target := Get(r, 8120)
	if target == 0 {
		return nil
	}
	if e.Sec() < Get(r, 9120) {
		return Deny("Egypt mission fight is not finished")
	}
	fight, err := readPrivate[*egyptMissionFight](r, egyptMissionFightKey)
	if err != nil {
		return err
	}
	if fight == nil || fight.Target != target {
		return Deny("Egypt fight state missing")
	}
	losses := map[int64]int64{}
	rate := e.Config.Constants.N("EGYPT_MISSION_SOLDIER_DIE_RATE")
	if !fight.Won {
		rate = 1000
	}
	if rate < 0 || rate > 1000 {
		return Deny("Egypt casualty configuration invalid")
	}
	for _, unit := range fight.My {
		build := e.Config.Get("EgyptSoldierType", unit.Type).N("build")
		loss := (unit.Count*rate + 999) / 1000
		loss = min(loss, Get(r, Key(38113, build)))
		r.Set(Key(38113, build), Get(r, Key(38113, build))-loss)
		losses[unit.Type] = loss
		if fight.Auto {
			r.Set(Key(22120, unit.Type), Get(r, Key(22120, unit.Type))+loss)
		}
	}
	if fight.Won {
		if err = e.egyptMissionWonTile(r, target, fight.Auto); err != nil {
			return err
		}
		r.Set(5120, target)
	} else {
		r.Set(5120, fight.Near)
	}
	result := egyptMissionResult{target, e.Sec(), fight.Won, fight.MyPower, fight.EnemyPower, losses}
	if err = writePrivate(r, "egypt:mission:last-result", result); err != nil {
		return err
	}
	delete(r.Data, egyptMissionFightKey)
	r.Set(8120, 0)
	r.Set(9120, 0)
	r.Set(16120, target)
	r.Set(17120, 0)
	return e.EgyptSync(r)
}

func (e *Engine) egyptMissionWonTile(r *storage.Role, target int64, auto bool) error {
	tile := e.Config.Get("EgyptMissionTile", target)
	if tile == nil {
		return Deny("unknown Egypt conquered tile")
	}
	if err := e.validateEgyptSkills(tile.A("skill_list"), nil); err != nil {
		return err
	}
	r.Set(Key(2120, target), true)
	r.Set(Key(10120, target), true)
	r.Set(Key(11120, target), e.Sec())
	if auto {
		if err := writePrivate(r, egyptMissionAutoTileKey(target), true); err != nil {
			return err
		}
	}
	if tile.N("type") == 4 {
		area := e.Config.Get("EgyptMissionArea", tile.N("area"))
		if err := e.validateEgyptSkills(area.A("skill_list"), nil); err != nil {
			return err
		}
		r.Set(Key(3120, area.N("tid")), true)
		r.Set(Key(12120, area.N("tid")), true)
		r.Set(Key(13120, area.N("tid")), e.Sec())
		if auto {
			if err := writePrivate(r, egyptMissionAutoAreaKey(area.N("tid")), true); err != nil {
				return err
			}
		}
		for _, boss := range e.Config.Tables["EgyptMissionTile"] {
			if boss.N("area") == area.N("tid") && boss.N("type") == 4 {
				r.Set(Key(2120, boss.N("tid")), true)
			}
		}
	}
	chapter := e.egyptTileChapter(target)
	all := true
	for _, row := range e.Config.Tables["EgyptMissionTile"] {
		if e.egyptTileChapter(row.N("tid")) == chapter && Get(r, Key(2120, row.N("tid"))) == 0 {
			all = false
			break
		}
	}
	if all {
		r.Set(Key(15120, chapter), true)
		if auto {
			r.Set(24120, chapter)
		}
	}
	if auto {
		r.Set(21120, Get(r, 21120)+1)
	}
	return nil
}

func (e *Engine) ClaimEgyptMissionTiles(r *storage.Role) (*Award, error) {
	if err := e.requireEgyptMission(r); err != nil {
		return nil, err
	}
	a := NewAward()
	for _, tile := range e.Config.Tables["EgyptMissionTile"] {
		id := tile.N("tid")
		if Get(r, Key(10120, id)) == 0 {
			continue
		}
		if Get(r, Key(2120, id)) == 0 {
			return nil, Deny("unconquered Egypt tile award")
		}
		if err := e.egyptGrantArrays(r, a, tile.A("award"), tile.A("count")); err != nil {
			return nil, err
		}
		if err := e.egyptMissionRecordAward(r, egyptMissionAutoTileKey(id), tile.A("award"), tile.A("count")); err != nil {
			return nil, err
		}
		r.Set(Key(10120, id), false)
		r.Set(Key(11120, id), 0)
	}
	for _, area := range e.Config.Tables["EgyptMissionArea"] {
		id := area.N("tid")
		if Get(r, Key(12120, id)) == 0 {
			continue
		}
		if Get(r, Key(3120, id)) == 0 {
			return nil, Deny("unconquered Egypt area award")
		}
		if err := e.egyptGrantArrays(r, a, area.A("award"), area.A("count")); err != nil {
			return nil, err
		}
		if err := e.egyptMissionRecordAward(r, egyptMissionAutoAreaKey(id), area.A("award"), area.A("count")); err != nil {
			return nil, err
		}
		r.Set(Key(12120, id), false)
		r.Set(Key(13120, id), 0)
	}
	return a, nil
}

func (e *Engine) SwitchEgyptMissionChapter(r *storage.Role, id int64) error {
	if err := e.requireEgyptMission(r); err != nil {
		return err
	}
	chapter := e.Config.Get("EgyptMissionChapter", id)
	if chapter == nil {
		return Deny("unknown Egypt mission chapter")
	}
	if Get(r, 6120) > 0 || Get(r, 8120) > 0 {
		return Deny("Egypt team is busy")
	}
	if id > 1 && Get(r, Key(15120, id-1)) == 0 {
		return Deny("Egypt previous chapter incomplete")
	}
	r.Set(1120, id)
	r.Set(5120, chapter.N("init_tile"))
	r.Set(Key(2120, chapter.N("init_tile")), true)
	r.Set(16120, 0)
	return nil
}

func (e *Engine) ClaimEgyptMissionAchievement(r *storage.Role, id int64) (*Award, error) {
	if err := e.requireEgyptMission(r); err != nil {
		return nil, err
	}
	row := e.Config.Get("EgyptMissionAchieve", id)
	if row == nil {
		return nil, Deny("unknown Egypt mission achievement")
	}
	a := NewAward()
	if Get(r, Key(4120, id)) > 0 {
		return a, nil
	}
	if err := e.Require(r, row["con"], 0); err != nil {
		return nil, err
	}
	if err := e.egyptGrantArrays(r, a, row.A("award_item"), row.A("award_count")); err != nil {
		return nil, err
	}
	r.Set(Key(4120, id), true)
	return a, nil
}

func (e *Engine) EgyptMissionCondition(r *storage.Role, kind int64, args []any) (int64, bool, error) {
	arg := func(i int) int64 {
		if i < len(args) {
			return gameconfig.Number(args[i])
		}
		return 0
	}
	flag := func(v bool) int64 {
		if v {
			return 1
		}
		return 0
	}
	switch kind {
	case 109:
		var count int64
		for _, tile := range e.Config.Tables["EgyptMissionTile"] {
			if tile.N("area") == arg(1) && Get(r, Key(2120, tile.N("tid"))) > 0 {
				count++
			}
		}
		return count, true, nil
	case 110:
		var cities, owned int64
		for _, tile := range e.Config.Tables["EgyptMissionTile"] {
			if tile.N("area") == arg(0) && tile.N("type") == 3 {
				cities++
				if Get(r, Key(2120, tile.N("tid"))) > 0 {
					owned++
				}
			}
		}
		return flag(cities == owned && Get(r, Key(3120, arg(0))) > 0), true, nil
	case 111:
		return flag(Get(r, Key(3120, arg(0))) > 0), true, nil
	case 186:
		return flag(Get(r, Key(20113, arg(0))) > 0), true, nil
	case 219:
		return Get(r, Key(5113, arg(1))), true, nil
	}
	return 0, false, nil
}
