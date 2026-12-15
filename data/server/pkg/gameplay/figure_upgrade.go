package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Figure upgrades address the token, not the figure tid (client onLevelUpClick).
func (e *Engine) UpgradeFigure(r *storage.Role, token int64) error {
	item := e.Config.Get("Item", token)
	if item == nil || item.N("duration_time") != 0 {
		return Deny("timed figure upgrade rule unavailable")
	}
	var figure gameconfig.Row
	for _, row := range e.Config.Tables["LeaderFigure"] {
		for _, raw := range row.A("item") {
			if gameconfig.Number(raw) == token {
				figure = row
				break
			}
		}
		if figure != nil {
			break
		}
	}
	if figure == nil || figure.N("need") != 0 || len(figure.A("item")) != len(figure.A("rate")) {
		return Deny("invalid figure token")
	}
	lv := Get(r, Key(34003, token))
	if lv < 0 || lv >= 1000000 {
		return Deny("figure skill level limit")
	}
	var weighted int64
	for i, raw := range figure.A("item") {
		id := gameconfig.Number(raw)
		level := Get(r, Key(34003, id))
		if id == token {
			level++
		}
		rate := gameconfig.Number(figure.A("rate")[i])
		if rate < 0 || rate > 1000000 || level < 0 || level > 1000000 {
			return Deny("invalid figure skill multiplier")
		}
		weighted += level * rate
	}
	if weighted > 1000000 {
		return Deny("figure skill level limit")
	}
	for _, raw := range figure.A("skills") {
		if _, err := e.SkillValue(gameconfig.Number(raw), weighted); err != nil {
			return err
		}
	}
	if err := Spend(r, token, 1); err != nil {
		return err
	}
	r.Set(Key(34003, token), lv+1)
	return nil
}
