package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SongPrivilegeActive(r *storage.Role) bool {
	return Get(r, Key(2096, 5)) != 0 || Get(r, Key(1096, 5)) > e.Sec()
}
func (e *Engine) SongPrivilegeSync(r *storage.Role) {
	if !e.SongPrivilegeActive(r) {
		r.Set(5164, false)
	}
}
func (e *Engine) TrySongPrivilege(r *storage.Role) error {
	if Get(r, Key(2004, 5901)) == 0 || Get(r, Key(2004, 5911)) == 0 {
		return Deny("song privilege trial locked")
	}
	if Get(r, 45164) != 0 || e.SongPrivilegeActive(r) {
		return Deny("song privilege trial already used or active")
	}
	duration := e.Config.Constants.N("SONG_CARD_TRY_TIME")
	if duration <= 0 || e.Sec() > songSafeMax-duration || e.Config.Get("LimitTimePrivilege", 5) == nil {
		return Deny("song privilege trial configuration unavailable")
	}
	r.Set(45164, true)
	r.Set(Key(1096, 5), e.Sec()+duration)
	return nil
}
func (e *Engine) songPrivilegeEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	if !e.SongPrivilegeActive(r) {
		return nil
	}
	ids, levels := e.Config.Constants.A("SONG_PRIVILEGE_CARD_SKILL"), e.Config.Constants.A("SONG_PRIVILEGE_CARD_SKILL_LV")
	if len(ids) != len(levels) {
		return Deny("song privilege skill mismatch")
	}
	for i, raw := range ids {
		id := gameconfig.Number(raw)
		row := e.Config.Get("Skill", id)
		if row == nil {
			return Deny("song privilege skill unavailable")
		}
		value, err := e.SkillValue(id, gameconfig.Number(levels[i]))
		if err != nil {
			return err
		}
		if err = apply(row.N("effect"), row.N("effect_arg"), value); err != nil {
			return err
		}
	}
	return nil
}

// Automatic repairs use the same real fully-paid repair path as manual repair.
// Credit remains unavailable; insufficient money refuses the whole departure.
func (e *Engine) songAutomaticRepair(r *storage.Role, damage int64) error {
	if Get(r, 5164) == 0 {
		return nil
	}
	if !e.SongPrivilegeActive(r) {
		return Deny("song automatic repair privilege expired")
	}
	car, err := e.SongCarAttributes(r)
	if err != nil {
		return err
	}
	occupied := Get(r, 12164)
	if damage <= car.Durability-occupied {
		return nil
	}
	if damage > car.Durability {
		return Deny("song route damage exceeds maximum durability")
	}
	if occupied <= 0 {
		return Deny("song automatic repair unavailable")
	}
	before := Get(r, Key(13005, 154002))
	debtBefore := Get(r, 50164)
	_, err = e.songDevelopment(r, "repairCar", gameconfig.Row{"count": occupied})
	if err != nil {
		return err
	}
	if Get(r, 50164) != debtBefore {
		return Deny("song automatic repair requires full payment")
	}
	state(r)["song:next:repair-value"] = occupied
	state(r)["song:next:repair-cost"] = before - Get(r, Key(13005, 154002))
	return nil
}
