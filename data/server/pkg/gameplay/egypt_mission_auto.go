package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

func egyptMissionAutoTileKey(id int64) string {
	return "egypt:mission:auto-pending:tile:" + strconv.FormatInt(id, 10)
}
func egyptMissionAutoAreaKey(id int64) string {
	return "egypt:mission:auto-pending:area:" + strconv.FormatInt(id, 10)
}

// The original client drives normal move/arrival/fight/claim requests while the
// toggle is enabled. This grants a one-time configured trial, never a purchase.
func (e *Engine) TryEgyptAutoFight(r *storage.Role) error {
	if err := e.requireEgyptMission(r); err != nil {
		return err
	}
	if Get(r, 20120) > 0 {
		return nil
	}
	duration := e.Config.Constants.N("EGYPT_MISSION_AUTO_TRY_TIME")
	if duration <= 0 || e.Config.Get("LimitTimePrivilege", 8) == nil {
		return Deny("Egypt automatic battle trial unavailable")
	}
	r.Set(20120, true)
	r.Set(Key(1096, 8), max(Get(r, Key(1096, 8)), e.Sec()+duration))
	return e.egyptMissionAutoSync(r)
}

func (e *Engine) egyptMissionAutoActive(r *storage.Role, id int64) bool {
	return Get(r, Key(2096, id)) > 0 || Get(r, Key(1096, id)) > e.Sec()
}

func (e *Engine) egyptMissionAutoSync(r *storage.Role) error {
	for _, id := range []int64{4, 8} {
		r.Set(Key(3096, id), e.egyptMissionAutoActive(r, id))
	}
	if !e.egyptMissionAutoActive(r, 4) && !e.egyptMissionAutoActive(r, 8) {
		r.Set(18120, false)
	}
	return nil
}

func (e *Engine) SetEgyptAutoFight(r *storage.Role, open bool) error {
	if err := e.requireEgyptMission(r); err != nil {
		return err
	}
	if open && !e.egyptMissionAutoActive(r, 4) && !e.egyptMissionAutoActive(r, 8) {
		return Deny("Egypt automatic battle privilege inactive")
	}
	r.Set(18120, open)
	r.Set(25120, false)
	return nil
}

func (e *Engine) ClearEgyptAutoRecord(r *storage.Role) error {
	if err := e.requireEgyptMission(r); err != nil {
		return err
	}
	r.Set(21120, 0)
	r.Set(24120, 0)
	r.Set(25120, false)
	for raw := range r.Attributes {
		key, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return err
		}
		if key%100000 == 22120 || key%100000 == 23120 {
			r.Set(key, 0)
		}
	}
	return nil
}

func (e *Engine) egyptMissionRecordAward(r *storage.Role, key string, items, counts []any) error {
	auto, err := readPrivate[bool](r, key)
	if err != nil {
		return err
	}
	if !auto {
		return nil
	}
	if len(items) != len(counts) {
		return Deny("Egypt automatic award mismatch")
	}
	for i, raw := range items {
		id, count := gameconfig.Number(raw), gameconfig.Number(counts[i])
		if id <= 0 || count <= 0 {
			return Deny("Egypt automatic award invalid")
		}
		// Original eachAutoRecordAward passes the index directly to item slots.
		r.Set(Key(23120, id), Get(r, Key(23120, id))+count)
	}
	delete(r.Data, key)
	return nil
}
