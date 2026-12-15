package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const songSafeMax int64 = 9007199254740991

func (e *Engine) songRow(table, field string, id, level int64) gameconfig.Row {
	// cfg556 tables use contiguous IDs. Validate both indexed fields before
	// accepting a direct lookup; retain the general scan for a different layout.
	var key int64
	switch table {
	case "SongCarPartLv":
		key = (id-1)*100 + level
	case "SongCityInvest":
		key = (id-1)*101 + level + 1
	case "SongAreaLv":
		key = (id-1)*11 + level + 1
	}
	if key > 0 {
		row := e.Config.Get(table, key)
		if row != nil && row.N(field) == id && row.N("lv") == level {
			return row
		}
	}
	for _, row := range e.Config.Tables[table] {
		if row.N(field) == id && row.N("lv") == level {
			return row
		}
	}
	return nil
}
func (e *Engine) SongRefresh(r *storage.Role) error {
	if Get(r, Key(2004, 5901)) == 0 {
		return nil
	}
	if e.Config.Get("SongCarLv", 1) == nil || e.Config.Get("SongCity", e.Config.Constants.N("SONG_DEFAULT_STAY_CITY")) == nil {
		return Deny("song configuration unavailable")
	}
	if state(r)["song:initialized"] == 0 {
		if Get(r, 19164) == 0 {
			r.Set(19164, e.Sec())
		}
		if Get(r, 2164) == 0 {
			r.Set(2164, e.Config.Constants.N("SONG_DEFAULT_STAY_CITY"))
		}
		if Get(r, 14164) == 0 {
			r.Set(14164, 1)
		}
		for _, part := range e.Config.Tables["SongCarPart"] {
			if Get(r, Key(15164, part.N("tid"))) == 0 {
				r.Set(Key(15164, part.N("tid")), 1)
			}
		}
		for _, area := range e.Config.Tables["SongArea"] {
			if len(area.A("unlock_con")) == 0 {
				r.Set(Key(7164, area.N("tid")), 1)
			}
		}
		state(r)["song:initialized"] = 1
	}
	for _, city := range e.Config.Tables["SongCity"] {
		r.Set(Key(73164, city.N("tid")), Get(r, Key(7164, city.N("area"))) > 0)
	}
	// Compatibility policy: the title's total-money milestone comes from the
	// actual lifetime acquisition ledger, never a client-supplied trade amount.
	r.Set(71164, max(Get(r, 71164), Get(r, Key(2005, e.Config.Constants.N("SONG_DYNASTY_MONEY_ITEM")))))
	power, err := e.SongPower(r)
	if err != nil {
		return err
	}
	r.Set(43164, power)
	if err := e.SongTravelSync(r); err != nil {
		return err
	}
	e.SongPrivilegeSync(r)
	e.SongRewardDaily(r)
	if err := e.SongTaskSync(r); err != nil {
		return err
	}
	return e.songMarketSync(r)
}
func (e *Engine) SongValue(r *storage.Role, kind int64, args []any) (int64, bool, error) {
	arg := func(i int) int64 {
		if i < len(args) {
			return gameconfig.Number(args[i])
		}
		return 0
	}
	cityValue := func(id int64, field string) int64 {
		city := e.Config.Get("SongCity", id)
		if city == nil || Get(r, Key(73164, id)) == 0 {
			return 0
		}
		return e.songRow("SongCityInvest", "type", city.N("type"), Get(r, Key(9164, id))).N(field)
	}
	areaMin := func(id int64, field string, levels bool) int64 {
		value := int64(-1)
		for _, city := range e.Config.Tables["SongCity"] {
			if city.N("area") != id {
				continue
			}
			n := cityValue(city.N("tid"), field)
			if levels {
				n = Get(r, Key(9164, city.N("tid")))
			}
			if value < 0 || n < value {
				value = n
			}
		}
		return max(0, value)
	}
	switch kind {
	case 246:
		return Get(r, Key(32164, arg(1))), true, nil
	case 247:
		return areaMin(arg(1), "", true), true, nil
	case 248:
		return areaMin(arg(1), "market_share", false), true, nil
	case 249:
		return Get(r, 14164), true, nil
	case 250:
		value := int64(-1)
		for _, part := range e.Config.Tables["SongCarPart"] {
			n := Get(r, Key(15164, part.N("tid")))
			if value < 0 || n < value {
				value = n
			}
		}
		return max(0, value), true, nil
	case 252:
		return Get(r, 34164), true, nil
	case 253:
		return cityValue(arg(1), "reputation"), true, nil
	case 254:
		var total int64
		for _, city := range e.Config.Tables["SongCity"] {
			if city.N("area") == arg(1) {
				total += cityValue(city.N("tid"), "reputation")
			}
		}
		return total, true, nil
	case 255:
		var total int64
		for _, city := range e.Config.Tables["SongCity"] {
			total += cityValue(city.N("tid"), "reputation")
		}
		return total, true, nil
	case 256:
		return Get(r, 37164), true, nil
	case 257:
		return Get(r, 38164), true, nil
	case 258:
		return Get(r, 39164), true, nil
	case 259:
		var total int64
		for _, city := range e.Config.Tables["SongCity"] {
			total += Get(r, Key(9164, city.N("tid")))
		}
		return total, true, nil
	case 261:
		return Get(r, 40164), true, nil
	case 262:
		return Get(r, Key(6005, 154001)), true, nil
	case 263:
		return Get(r, 36164), true, nil
	case 264:
		return Get(r, 35164), true, nil
	case 265:
		if Get(r, 2164) == arg(0) {
			return 1, true, nil
		}
		return 0, true, nil
	case 266:
		var total int64
		for _, pos := range e.Config.Tables["SongFollowPos"] {
			if Get(r, Key(20164, pos.N("tid"))) > 0 {
				total++
			}
		}
		return total, true, nil
	case 269:
		return cityValue(arg(1), "market_share"), true, nil
	case 270:
		if Get(r, Key(7164, arg(0))) > 0 {
			return 1, true, nil
		}
		return 0, true, nil
	}
	return 0, false, nil
}

type SongCarStats struct{ Heavy, Speed, Durability, Bargain, BargainRate, RepairReduction int64 }

func (e *Engine) SongCarAttributes(r *storage.Role) (SongCarStats, error) {
	values := map[int64]int64{6300: e.Config.Constants.N("SONG_CAR_INIT_HEAVY"), 6303: e.Config.Constants.N("SONG_CAR_INIT_SPEED"), 6306: e.Config.Constants.N("SONG_CAR_INIT_DURABILITY"), 6309: e.Config.Constants.N("SONG_CAR_INIT_BARGAIN_VALUE"), 6312: e.Config.Constants.N("SONG_CAR_INIT_BARGAIN_RATE")}
	if err := e.companionEffects(r, func(effect, arg, value int64) error {
		if arg == 0 && effect >= 6300 && effect <= 6336 {
			if value < 0 || values[effect] > songSafeMax-value {
				return Deny("song effect overflow")
			}
			values[effect] += value
		}
		return nil
	}); err != nil {
		return SongCarStats{}, err
	}
	calc := func(flat, rate int64) (int64, error) {
		a, b := values[flat], values[rate]
		if a < 0 || b < 0 || b > 1000000 || a > songSafeMax/(1000+b) {
			return 0, Deny("song car statistic overflow")
		}
		v := a * (1000 + b) / 1000
		if values[flat+2] < 0 || v > songSafeMax-values[flat+2] {
			return 0, Deny("song final car statistic overflow")
		}
		return v + values[flat+2], nil
	}
	out := SongCarStats{BargainRate: values[6312], RepairReduction: values[6321]}
	var err error
	if out.Heavy, err = calc(6300, 6301); err != nil {
		return out, err
	}
	if out.Speed, err = calc(6303, 6304); err != nil {
		return out, err
	}
	if out.Durability, err = calc(6306, 6307); err != nil {
		return out, err
	}
	if out.Bargain, err = calc(6309, 6310); err != nil {
		return out, err
	}
	return out, nil
}
