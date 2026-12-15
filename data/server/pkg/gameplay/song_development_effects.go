package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SongEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if Get(r, Key(2004, 5901)) == 0 {
		return nil
	}
	if err := e.songPriceCycleEffects(r, apply); err != nil {
		return err
	}
	if err := e.songPrivilegeEffects(r, apply); err != nil {
		return err
	}
	if err := e.songFollowEffects(r, apply); err != nil {
		return err
	}
	skill := func(id, level int64) error {
		if level <= 0 {
			return nil
		}
		row := e.Config.Get("Skill", id)
		if row == nil {
			return Deny("song skill unavailable")
		}
		value, err := e.SkillValue(id, level)
		if err != nil {
			return err
		}
		return apply(row.N("effect"), row.N("effect_arg"), value)
	}
	skills := func(row gameconfig.Row) error {
		if len(row.A("skill")) != len(row.A("skill_lv")) {
			return Deny("song skill levels unavailable")
		}
		for i, raw := range row.A("skill") {
			if err := skill(gameconfig.Number(raw), gameconfig.Number(row.A("skill_lv")[i])); err != nil {
				return err
			}
		}
		return nil
	}
	car := e.Config.Get("SongCarLv", Get(r, 14164))
	if car != nil {
		if err := skills(car); err != nil {
			return err
		}
	}
	for _, part := range e.Config.Tables["SongCarPart"] {
		row := e.songRow("SongCarPartLv", "part", part.N("tid"), Get(r, Key(15164, part.N("tid"))))
		if row != nil {
			if err := skill(row.N("skill"), row.N("skill_lv")); err != nil {
				return err
			}
		}
	}
	for _, area := range e.Config.Tables["SongArea"] {
		id := area.N("tid")
		if Get(r, Key(7164, id)) == 0 {
			continue
		}
		row := e.songRow("SongAreaLv", "area", id, Get(r, Key(32164, id)))
		if row == nil {
			return Deny("song area level unavailable")
		}
		if err := skills(row); err != nil {
			return err
		}
		if err := apply(6316, id, row.N("goods_stock_up")); err != nil {
			return err
		}
	}
	for _, city := range e.Config.Tables["SongCity"] {
		id := city.N("tid")
		if Get(r, Key(73164, id)) == 0 {
			continue
		}
		row := e.songRow("SongCityInvest", "type", city.N("type"), Get(r, Key(9164, id)))
		if row == nil {
			return Deny("song city investment unavailable")
		}
		if err := skills(row); err != nil {
			return err
		}
		for _, pair := range []struct {
			effect int64
			field  string
		}{{6313, "market_share"}, {6314, "dividend_value"}, {6315, "reputation"}} {
			if err := apply(pair.effect, id, row.N(pair.field)); err != nil {
				return err
			}
		}
	}
	title := e.Config.Get("SongTitleLv", Get(r, 21164))
	if title == nil {
		return Deny("song title level unavailable")
	}
	if err := skills(title); err != nil {
		return err
	}
	if len(title.A("giant_effect_skill_lv")) != len(e.Config.Constants.A("SONG_TITLE_GIANT_SKILL")) {
		return Deny("song title giant skills unavailable")
	}
	for i, raw := range e.Config.Constants.A("SONG_TITLE_GIANT_SKILL") {
		if err := skill(gameconfig.Number(raw), gameconfig.Number(title.A("giant_effect_skill_lv")[i])); err != nil {
			return err
		}
	}
	return nil
}
func (e *Engine) SongPower(r *storage.Role) (int64, error) {
	if Get(r, Key(2004, 5901)) == 0 {
		return 0, nil
	}
	var total int64
	add := func(value int64) error {
		if value < 0 || total > songSafeMax-value {
			return Deny("song power overflow")
		}
		total += value
		return nil
	}
	if row := e.Config.Get("SongCarLv", Get(r, 14164)); row != nil {
		if err := add(row.N("power")); err != nil {
			return 0, err
		}
	}
	for _, part := range e.Config.Tables["SongCarPart"] {
		row := e.songRow("SongCarPartLv", "part", part.N("tid"), Get(r, Key(15164, part.N("tid"))))
		if err := add(row.N("power")); err != nil {
			return 0, err
		}
	}
	for _, city := range e.Config.Tables["SongCity"] {
		if Get(r, Key(73164, city.N("tid"))) > 0 {
			row := e.songRow("SongCityInvest", "type", city.N("type"), Get(r, Key(9164, city.N("tid"))))
			if err := add(row.N("power")); err != nil {
				return 0, err
			}
		}
	}
	return total, nil
}
