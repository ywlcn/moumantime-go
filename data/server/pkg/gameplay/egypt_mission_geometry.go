package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type EgyptMissionUnit struct {
	Soldier int64   `json:"soldier"`
	Type    int64   `json:"type"`
	Count   int64   `json:"count"`
	Attack  float64 `json:"atk"`
	HP      float64 `json:"hp"`
}

func (e *Engine) egyptTileChapter(id int64) int64 {
	return e.Config.Get("EgyptMissionArea", e.Config.Get("EgyptMissionTile", id).N("area")).N("chapter")
}
func (e *Engine) EgyptTilesConnected(a, b int64) bool {
	left, right := e.Config.Get("EgyptMissionTile", a), e.Config.Get("EgyptMissionTile", b)
	if left == nil || right == nil || e.egyptTileChapter(a) != e.egyptTileChapter(b) {
		return false
	}
	p, q := left.A("tile_index"), right.A("tile_index")
	if len(p) != 2 || len(q) != 2 {
		return false
	}
	x, y, u, v := gameconfig.Number(p[0]), gameconfig.Number(p[1]), gameconfig.Number(q[0]), gameconfig.Number(q[1])
	if x == u {
		return y+1 == v || y-1 == v
	}
	if u != x-1 && u != x+1 {
		return false
	}
	if x%2 == 0 {
		return v == y-1 || v == y
	}
	return v == y || v == y+1
}

func (e *Engine) EgyptMissionNear(target, near int64) bool {
	row := e.Config.Get("EgyptMissionTile", target)
	if row.N("type") != 4 {
		return e.EgyptTilesConnected(target, near)
	}
	for _, tile := range e.Config.Tables["EgyptMissionTile"] {
		if tile.N("type") == 4 && tile.N("area") == row.N("area") && e.EgyptTilesConnected(tile.N("tid"), near) {
			return true
		}
	}
	return false
}

func (e *Engine) EgyptMissionPower(units, enemies []EgyptMissionUnit, morale float64) (int64, error) {
	var power float64
	for _, unit := range units {
		kind := e.Config.Get("EgyptSoldierType", unit.Type)
		var opposite int64
		for _, enemy := range enemies {
			if enemy.Type == kind.N("restrict_type") {
				opposite = enemy.Count
				break
			}
		}
		count := min(unit.Count, opposite)
		single := unit.Attack * unit.HP / float64(max(1, e.Config.Constants.N("SINGLE_SOLDIER_POWER_RATE")))
		power += single*float64(count)*(1+float64(kind.N("restrict_rate"))/1000) + single*float64(unit.Count-count)
	}
	power = math.Floor(power * morale)
	if math.IsNaN(power) || math.IsInf(power, 0) || power < 0 || power > 9e14 {
		return 0, Deny("Egypt mission power overflow")
	}
	return int64(power), nil
}

func (e *Engine) egyptMissionMyUnits(r *storage.Role) ([]EgyptMissionUnit, error) {
	units := []EgyptMissionUnit{}
	for _, kind := range e.Config.Tables["EgyptSoldierType"] {
		id := kind.N("tid")
		count := Get(r, Key(38113, kind.N("build")))
		if count <= 0 {
			continue
		}
		unit := Get(r, Key(24113, id))
		if e.Config.Get("EgyptSoldier", unit) == nil {
			return nil, Deny("Egypt mission soldier tier missing")
		}
		props, err := e.EgyptSoldierProps(r, id)
		if err != nil {
			return nil, err
		}
		units = append(units, EgyptMissionUnit{unit, id, count, props[404], props[407]})
	}
	return units, nil
}

func (e *Engine) egyptMissionEnemyUnits(target int64) ([]EgyptMissionUnit, error) {
	tile := e.Config.Get("EgyptMissionTile", target)
	if tile == nil {
		return nil, Deny("unknown Egypt mission tile")
	}
	ids, counts := tile.A("army_soldier"), tile.A("army_count")
	if tile.N("type") == 4 {
		area := e.Config.Get("EgyptMissionArea", tile.N("area"))
		ids, counts = area.A("army_soldier"), area.A("army_count")
	}
	if len(ids) != len(counts) {
		return nil, Deny("Egypt mission army configuration mismatch")
	}
	units := []EgyptMissionUnit{}
	for i, id := range ids {
		unit := e.Config.Get("EgyptSoldier", gameconfig.Number(id))
		n := gameconfig.Number(counts[i])
		if unit == nil || n < 0 {
			return nil, Deny("unknown Egypt enemy soldier")
		}
		if n > 0 {
			units = append(units, EgyptMissionUnit{unit.N("tid"), unit.N("type"), n, float64(unit.N("dmg")), float64(unit.N("hp"))})
		}
	}
	return units, nil
}

func (e *Engine) egyptMissionMorale(r *storage.Role, target int64) (float64, error) {
	row := e.Config.Get("EgyptMissionTile", target)
	if row.N("type") != 4 {
		return 1, nil
	}
	area := row.N("area")
	var n int64
	for _, tile := range e.Config.Tables["EgyptMissionTile"] {
		if tile.N("area") == area && Get(r, Key(2120, tile.N("tid"))) == 0 {
			n += tile.N("morale")
		}
	}
	c := e.Config.Constants
	den := c.N("EGYPT_MISSION_MORALE_FIX_N3")
	if den == 0 {
		return 0, Deny("Egypt morale exponent missing")
	}
	fix := float64(c.N("EGYPT_MISSION_MORALE_FIX_N1"))*math.Pow(float64(n), float64(c.N("EGYPT_MISSION_MORALE_FIX_N2"))/float64(den)) + float64(c.N("EGYPT_MISSION_MORALE_FIX_N4")*n)
	return 1 + fix/1000, nil
}
