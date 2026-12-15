package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func inventWeighted(weights []any) (int, error) {
	total := int64(0)
	for _, raw := range weights {
		v := gameconfig.Number(raw)
		if v < 0 || total > 9007199254740991-v {
			return 0, Deny("invalid invention weight")
		}
		total += v
	}
	if total <= 0 {
		return 0, Deny("empty invention weight")
	}
	roll, err := randomBelow(total)
	if err != nil {
		return 0, err
	}
	for i, raw := range weights {
		v := gameconfig.Number(raw)
		if roll < v {
			return i, nil
		}
		roll -= v
	}
	return 0, Deny("invalid invention roll")
}
func (e *Engine) nextInventUID(r *storage.Role, p *InventProgress) (int64, error) {
	if r.ID <= 0 || r.ID > 90071992547 || p.Sequence < 0 || p.Sequence >= 99999 {
		return 0, Deny("invention id range exhausted")
	}
	p.Sequence++
	// Project IDs enter the client's (uid*100+quality) attribute sub-key.
	// Keep projects role-local and small; instance IDs below are global values.
	return p.Sequence, nil
}

func (e *Engine) nextInventInstanceUID(r *storage.Role, p *InventProgress) (int64, error) {
	id, err := e.nextInventUID(r, p)
	if err != nil {
		return 0, err
	}
	return r.ID*100000 + id, nil
}
func (e *Engine) inventProjectByQuality(quality int64) gameconfig.Row {
	for _, row := range e.Config.Tables["InventProject"] {
		if row.N("quality") == quality {
			return row
		}
	}
	return nil
}

func (e *Engine) InventRefreshProjects(r *storage.Role) error {
	if Get(r, Key(2004, 6400)) == 0 {
		return nil
	}
	p, err := e.inventProgress(r)
	if err != nil {
		return err
	}
	day := (e.Sec() + 28800) / 86400
	if p.ProjectDay == day {
		return nil
	}
	projects, err := readPrivate[map[int64]InventProject](r, InventProjectsKey)
	if err != nil {
		return err
	}
	if projects == nil {
		projects = map[int64]InventProject{}
	}
	count := min(e.Config.Constants.N("INVENT_PROJECT_REFRESH_COUNT"), e.Config.Constants.N("INVENT_PROJECT_MAX")-int64(len(projects)))
	if count < 0 {
		return Deny("too many persisted invention projects")
	}
	lv := e.Config.Get("InventInvestLv", Get(r, 1333))
	if lv == nil || len(lv.A("project_quality")) != len(lv.A("project_quality_weights")) {
		return Deny("missing invention investment level")
	}
	for i := int64(0); i < count; i++ {
		pick, er := inventWeighted(lv.A("project_quality_weights"))
		if er != nil {
			return er
		}
		row := e.inventProjectByQuality(gameconfig.Number(lv.A("project_quality")[pick]))
		if row == nil {
			return Deny("missing invention project definition")
		}
		id, er := e.nextInventUID(r, p)
		if er != nil {
			return er
		}
		projects[id] = InventProject{UID: id, Tid: row.N("tid")}
	}
	p.ProjectDay = day
	if err = writePrivate(r, InventProjectsKey, projects); err != nil {
		return err
	}
	return e.saveInventProgress(r, p)
}

func (e *Engine) GrantInventBlueprint(r *storage.Role, a *Award, id, n int64, tradeable bool) error {
	if e.Config.Get("InventBlueprint", id) == nil || n < 0 {
		return Deny("invalid invention blueprint")
	}
	base := int64(14333)
	if tradeable {
		base = 15333
	}
	key := Key(base, id)
	if n > 9007199254740991 || Get(r, key) > 9007199254740991-n {
		return Deny("invention blueprint overflow")
	}
	if n == 0 {
		return nil
	}
	r.Set(key, Get(r, key)+n)
	a.IDs = append(a.IDs, key)
	a.Counts = append(a.Counts, n)
	return nil
}

// Native item74/effect30 is not a bag-use box in this client. Resolve the
// project-defined quality weight into a real owned blueprint counter.
func (e *Engine) GrantInventItem(r *storage.Role, a *Award, id, n int64) error {
	item := e.Config.Get("Item", id)
	if item == nil || n < 0 || n > 1000 {
		return Deny("invalid invention item grant")
	}
	if item.N("type") == 75 {
		return e.GrantInventBlueprint(r, a, id, n, false)
	}
	if item.N("type") != 74 || item.N("effect") != 30 || len(item.A("effect_param")) != 1 {
		return Deny("unsupported invention blueprint pack")
	}
	project := e.Config.Get("InventProject", gameconfig.Number(item.A("effect_param")[0]))
	if project == nil {
		return Deny("missing blueprint pack project")
	}
	for i := int64(0); i < n; i++ {
		q, err := inventWeighted(project.A("bp_weight"))
		if err != nil {
			return err
		}
		pool := []int64{}
		for _, bp := range e.Config.Tables["InventBlueprint"] {
			if e.Config.Get("Item", bp.N("tid")).N("quality") == int64(q) {
				pool = append(pool, bp.N("tid"))
			}
		}
		if len(pool) == 0 {
			return Deny("missing configured blueprint quality")
		}
		pick, err := randomBelow(int64(len(pool)))
		if err != nil {
			return err
		}
		if err = e.GrantInventBlueprint(r, a, pool[pick], 1, false); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) InventInvest(r *storage.Role, ids []int64) (any, error) {
	if err := e.inventAvailable(r); err != nil {
		return nil, err
	}
	if len(ids) < 1 || len(ids) > 30 {
		return nil, Deny("invalid invention investment list")
	}
	projects, err := readPrivate[map[int64]InventProject](r, InventProjectsKey)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	total, score := int64(0), int64(0)
	for _, id := range ids {
		v, ok := projects[id]
		row := e.Config.Get("InventProject", v.Tid)
		if !ok || seen[id] || v.EndTime != 0 || row == nil || row.N("invest_cost") <= 0 || row.N("duration_hour") <= 0 {
			return nil, Deny("invention project cannot be invested")
		}
		seen[id] = true
		total += row.N("invest_cost")
		score += row.N("invest_score")
	}
	if err = Spend(r, 100011, total); err != nil {
		return nil, err
	}
	list := []any{}
	for _, id := range ids {
		v := projects[id]
		v.EndTime = e.Sec() + e.Config.Get("InventProject", v.Tid).N("duration_hour")
		projects[id] = v
		list = append(list, map[string]any{"projectUid": id, "endTime": v.EndTime})
	}
	r.Set(2333, Get(r, 2333)+score)
	for {
		lv := Get(r, 1333)
		row := e.Config.Get("InventInvestLv", lv)
		next := e.Config.Get("InventInvestLv", lv+1)
		if row == nil || next == nil || Get(r, 2333) < row.N("need_score") {
			break
		}
		r.Set(1333, lv+1)
	}
	if err = writePrivate(r, InventProjectsKey, projects); err != nil {
		return nil, err
	}
	return map[string]any{"list": list}, nil
}

func (e *Engine) InventClaimProject(r *storage.Role, id int64) (*Award, error) {
	if err := e.inventAvailable(r); err != nil {
		return nil, err
	}
	projects, err := readPrivate[map[int64]InventProject](r, InventProjectsKey)
	if err != nil {
		return nil, err
	}
	v, ok := projects[id]
	if !ok || v.EndTime == 0 || v.EndTime > e.Sec() {
		return nil, Deny("invention project not ready")
	}
	row := e.Config.Get("InventProject", v.Tid)
	if row == nil || len(row.A("fixed_awards")) != len(row.A("fixed_awards_counts")) {
		return nil, Deny("invalid invention project prize")
	}
	a := NewAward()
	for i, raw := range row.A("fixed_awards") {
		if err = e.Grant(r, a, gameconfig.Number(raw), gameconfig.Number(row.A("fixed_awards_counts")[i])); err != nil {
			return nil, err
		}
	}
	if err = e.GrantInventItem(r, a, row.N("blueprint_item"), 1); err != nil {
		return nil, err
	}
	delete(projects, id)
	if err = writePrivate(r, InventProjectsKey, projects); err != nil {
		return nil, err
	}
	return a, nil
}

func (e *Engine) InventUpgradeProject(r *storage.Role, id int64) (any, error) {
	if err := e.inventAvailable(r); err != nil {
		return nil, err
	}
	projects, err := readPrivate[map[int64]InventProject](r, InventProjectsKey)
	if err != nil {
		return nil, err
	}
	v, ok := projects[id]
	row := e.Config.Get("InventProject", v.Tid)
	next := e.inventProjectByQuality(row.N("quality") + 1)
	if !ok || row == nil || next == nil || v.EndTime != 0 || v.UpgradeCount < 0 || v.UpgradeCount > 1000 || len(row.A("upgrade_costs")) != len(row.A("upgrade_costs_counts")) {
		return nil, Deny("invention project cannot upgrade")
	}
	for i, raw := range row.A("upgrade_costs") {
		if err = Spend(r, gameconfig.Number(raw), gameconfig.Number(row.A("upgrade_costs_counts")[i])); err != nil {
			return nil, err
		}
	}
	roll, err := randomBelow(1000)
	if err != nil {
		return nil, err
	}
	success := roll < min(int64(1000), row.N("success_rate")+v.UpgradeCount*row.N("success_rate_add"))
	if success {
		p, er := e.inventProgress(r)
		if er != nil {
			return nil, er
		}
		uid, er := e.nextInventUID(r, p)
		if er != nil {
			return nil, er
		}
		delete(projects, id)
		v = InventProject{UID: uid, Tid: next.N("tid")}
		projects[uid] = v
		if er = e.saveInventProgress(r, p); er != nil {
			return nil, er
		}
	} else {
		v.UpgradeCount++
		projects[id] = v
	}
	if err = writePrivate(r, InventProjectsKey, projects); err != nil {
		return nil, err
	}
	return map[string]any{"success": success, "newProject": v}, nil
}
