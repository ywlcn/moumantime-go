package gameplay

import (
	"maps"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func egyptAutoClone(r *storage.Role) *storage.Role {
	c := *r
	detachRoleCache(&c)
	c.Attributes = maps.Clone(r.Attributes)
	c.State = maps.Clone(r.State)
	c.Data = maps.Clone(r.Data)
	return &c
}

type EgyptBuildChange struct {
	BuildTid int64 `json:"buildTid" msgpack:"buildTid"`
	FromLv   int64 `json:"fromLv" msgpack:"fromLv"`
	ToLv     int64 `json:"toLv" msgpack:"toLv"`
}

// Local bounded policy: one level per eligible building, in configured order.
// Each candidate includes its workshops and real worker allocation atomically.
func (e *Engine) AutoUpgradeEgyptBuildings(r *storage.Role) ([]EgyptBuildChange, error) {
	if err := e.requireEgypt(r); err != nil {
		return nil, err
	}
	f := e.Config.Get("ButlerFun", 37)
	if f == nil {
		return nil, Deny("Egypt assistant unavailable")
	}
	for _, condition := range []any{f["unlock_con"], e.Config.Get("ButlerType", f.N("belong"))["unlock_con"]} {
		if err := e.Require(r, condition, 0); err != nil {
			return nil, err
		}
	}
	if Get(r, 29063) == 0 && !e.egyptMissionAutoActive(r, 4) {
		return nil, Deny("Egypt fast upgrade privilege inactive")
	}
	rows := append([]gameconfig.Row(nil), e.Config.Tables["EgyptBuild"]...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].N("upgrade_sequence") < rows[j].N("upgrade_sequence") })
	out := []EgyptBuildChange{}
	for _, b := range rows {
		id := b.N("tid")
		lv := Get(r, Key(20113, id))
		if lv == 0 || e.EgyptLevel(id, lv+1) == nil {
			continue
		}
		candidate := egyptAutoClone(r)
		err := func() error {
			if b.N("type") == 102 {
				if Get(candidate, Key(21113, id)) < e.EgyptChildMax(lv) {
					if err := e.LevelEgyptChild(candidate, id, true); err != nil {
						return err
					}
				}
				need := e.EgyptWorkerMax(lv+1, 0) - Get(candidate, Key(38113, id))
				if need > 0 {
					if err := e.AddEgyptWorker(candidate, id, need); err != nil {
						return err
					}
				}
			}
			return e.LevelEgyptBuild(candidate, id)
		}()
		if err != nil {
			if IsRefusal(err) {
				continue
			}
			return nil, err
		}
		*r = *candidate
		out = append(out, EgyptBuildChange{id, lv, lv + 1})
	}
	return out, nil
}
