package gameplay

import (
	"math"
	"shiguang/pkg/storage"
)

// PublicUserInfo is the current local profile, not an activity snapshot.
// Representative collectibles use the lowest owned configured ID, a stable
// local presentation rule; they never grant ownership or change equipment.
func (e *Engine) PublicUserInfo(r *storage.Role) (map[string]any, error) {
	if err := e.ProductionDerived(r); err != nil {
		return nil, err
	}
	first := func(table string, field int64) int64 {
		var result int64
		for _, row := range e.Config.Tables[table] {
			id := row.N("tid")
			if Get(r, Key(field, id)) > 0 && (result == 0 || id < result) {
				result = id
			}
		}
		return result
	}
	giant := first("Giant", 1022)
	skinIndex, effect := int64(0), int64(0)
	if giant != 0 {
		g, err := e.combatGiant(r, giant, 1)
		if err != nil {
			return nil, err
		}
		index := int64(0)
		for _, row := range e.Config.Tables["GiantSkin"] {
			if row.N("giant") != giant {
				continue
			}
			if row.N("tid") == g.Skin {
				skinIndex = index
				break
			}
			index++
		}
		effect = e.giantEffect(r, giant).N("tid")
	}
	mate := first("Mate", 1023)
	mateSkin := Get(r, Key(3023, mate))
	if mate != 0 && mateSkin == 0 {
		mateSkin = e.Config.Get("Mate", mate).N("default_skin")
	}
	techs, worth := int64(0), int64(0)
	for _, row := range e.Config.Tables["Tech"] {
		if Get(r, Key(1012, row.N("tid"))) > 0 {
			techs++
		}
	}
	for _, row := range e.Config.Tables["Build"] {
		if row.N("type") == 2 && Get(r, Key(3020, row.N("tid"))) > 0 {
			worth += int64(math.Floor(float64(Get(r, Key(7020, row.N("tid")))) * float64(e.Config.Get("ProdShow", row.N("res_tid")).N("prod_worth")) / 1000))
		}
	}
	car := Get(r, 2098)
	if e.Config.Get("Car", car) == nil || Get(r, Key(1098, car)) == 0 {
		car = 0
	}
	// These booleans only control navigation; endpoint-specific gates still apply.
	mod := func(id int64) bool { return Get(r, Key(2004, id)) > 0 }
	return map[string]any{"techCount": techs, "resInc": worth, "land": Get(r, Key(13005, 100021)), "people": Get(r, Key(13005, 100000)), "mission": Get(r, 1030), "giant": giant, "giantSkinIndex": skinIndex, "giantEffectTid": effect, "mateTid": mate, "mateSkinTid": mateSkin, "carTid": car, "houseUnlock": mod(6120), "wonderUnlock": mod(157), "wonderClose": Get(r, 3008) != 0, "assistUnlock": mod(149), "petTid": first("Pet", 1071), "ployUnlock": mod(5005), "bookUnlock": mod(5900), "astrologyTid": first("Astrology", 1320)}, nil
}
