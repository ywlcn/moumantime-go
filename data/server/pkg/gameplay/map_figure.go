package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) UnlockMapType(r *storage.Role, id int64) error {
	row := e.Config.Get("MapType", id)
	if row == nil {
		return Deny("unknown map type")
	}
	if Get(r, Key(14020, id)) != 0 {
		return nil
	}
	for _, con := range row.A("unlock_con") {
		if err := e.Require(r, con, 0); err != nil {
			return err
		}
	}
	r.Set(Key(14020, id), 1)
	return nil
}

func (e *Engine) leaderFigureToken(id int64) (gameconfig.Row, gameconfig.Row) {
	item := e.Config.Get("Item", id)
	if item == nil || item.N("type") != 13 || item.N("effect") != 0 {
		return nil, nil
	}
	for _, row := range e.Config.Tables["LeaderFigure"] {
		for _, raw := range row.A("item") {
			if gameconfig.Number(raw) == id {
				return row, item
			}
		}
	}
	return nil, nil
}

func (e *Engine) grantTimedFigure(r *storage.Role, a *Award, figure, item gameconfig.Row, n int64) error {
	duration := item.N("duration_time")
	if n < 1 || n > 10000 || duration <= 0 || duration > 9007199254740991/n {
		return Deny("invalid figure reward")
	}
	id := figure.N("tid")
	end := Get(r, Key(20003, id))
	if end == -1 {
		a.IDs = append(a.IDs, Key(20003, id))
		a.Counts = append(a.Counts, 0)
		return nil
	}
	base := max(end, e.Sec())
	add := duration * n
	if base > 9007199254740991-add {
		return Deny("figure expiry overflow")
	}
	r.Set(Key(20003, id), base+add)
	a.IDs = append(a.IDs, Key(20003, id))
	a.Counts = append(a.Counts, add)
	return nil
}

// Figure levels are the sum of activated item levels, not inventory counts.
func (e *Engine) figureLevel(r *storage.Role, id int64) int64 {
	var level int64
	for _, item := range e.Config.Get("LeaderFigure", id).A("item") {
		level += Get(r, Key(34003, gameconfig.Number(item)))
	}
	return level
}

func (e *Engine) UseFigure(r *storage.Role, id int64) error {
	row := e.Config.Get("LeaderFigure", id)
	if row == nil {
		return Deny("unknown leader figure")
	}
	if sex := row.N("sex"); sex != 0 && sex != Get(r, 9003) {
		return Deny("leader figure sex mismatch")
	}
	if !e.figureUnlocked(r, id) {
		return Deny("leader figure locked or expired")
	}
	r.Set(3003, id)
	return nil
}

func (e *Engine) figureUnlocked(r *storage.Role, id int64) bool {
	row := e.Config.Get("LeaderFigure", id)
	if row == nil {
		return false
	}
	unlocked := false
	switch row.N("need") {
	case 1:
		unlocked = Get(r, 1007) >= row.N("param")
	case 8:
		unlocked = e.figureLevel(r, row.N("belongTo")) >= row.N("param")
	case 0:
		timed := false
		for _, item := range row.A("item") {
			if e.Config.Get("Item", gameconfig.Number(item)).N("duration_time") > 0 {
				timed = true
			}
		}
		if timed {
			unlocked = Get(r, Key(20003, id)) >= e.Sec()
		} else {
			unlocked = e.figureLevel(r, id) > 0
		}
	}
	return unlocked
}
