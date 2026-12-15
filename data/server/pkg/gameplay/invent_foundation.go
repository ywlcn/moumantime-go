package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

const InventProgressKey = "invent:progress"
const InventProjectsKey = "invent:projects"

type InventProject struct {
	UID          int64 `json:"uid" msgpack:"uid"`
	Tid          int64 `json:"tid" msgpack:"tid"`
	EndTime      int64 `json:"endTime" msgpack:"endTime"`
	UpgradeCount int64 `json:"upgradeCount" msgpack:"upgradeCount"`
}
type InventSnapshot struct {
	ProjectList []InventProject `json:"projectList" msgpack:"projectList"`
	InventList  []InventPublic  `json:"inventList" msgpack:"inventList"`
}
type InventProgress struct {
	Sequence     int64  `json:"sequence"`
	ProjectDay   int64  `json:"projectDay"`
	Expansions   int64  `json:"expansions"`
	PasswordHash string `json:"passwordHash,omitempty"`
	Remember     bool   `json:"remember"`
	Verified     bool   `json:"verified"`
	ForceResetMS int64  `json:"forceResetMS"`
	ListingWeek  int64  `json:"listingWeek"`
}

func (e *Engine) inventProgress(r *storage.Role) (*InventProgress, error) {
	p, err := readPrivate[*InventProgress](r, InventProgressKey)
	if err != nil {
		return nil, err
	}
	if p == nil {
		p = &InventProgress{}
	}
	if p.ForceResetMS > 0 && p.ForceResetMS <= e.Sec()*1000 {
		p.PasswordHash = ""
		p.Remember = false
		p.Verified = false
		p.ForceResetMS = 0
	}
	return p, nil
}
func (e *Engine) saveInventProgress(r *storage.Role, p *InventProgress) error {
	r.Set(21333, p.PasswordHash != "")
	r.Set(22333, p.PasswordHash != "" && !p.Verified)
	r.Set(23333, p.ForceResetMS)
	return writePrivate(r, InventProgressKey, p)
}
func (e *Engine) inventAvailable(r *storage.Role) error {
	if Get(r, Key(2004, 6400)) == 0 {
		return Deny("invention module locked")
	}
	return nil
}

// Login explicitly re-locks a non-remembered secondary password. Ordinary Sync
// must not repeatedly re-lock it after a successful in-session verification.
func (e *Engine) InventLogin(r *storage.Role) error {
	if Get(r, Key(2004, 6400)) == 0 {
		return nil
	}
	p, err := e.inventProgress(r)
	if err != nil {
		return err
	}
	if p.PasswordHash != "" && !p.Remember {
		p.Verified = false
	}
	return e.saveInventProgress(r, p)
}

func (e *Engine) InventPrepare(r *storage.Role) error {
	if Get(r, Key(2004, 6400)) == 0 {
		return nil
	}
	p, err := e.inventProgress(r)
	if err != nil {
		return err
	}
	if Get(r, 6333) == 0 {
		r.Set(6333, e.Config.Constants.N("INVENT_BAG_INIT_COUNT"))
	}
	week := (e.Sec() + 28800 + 3*86400) / 604800
	if p.ListingWeek != week {
		p.ListingWeek = week
		r.Set(5333, 0)
	}
	records, er := readPrivate[map[int64]InventPublic](r, InventRecordsKey)
	if er != nil {
		return er
	}
	expired := false
	for id, v := range records {
		if v.State == 3 && v.ListingSaleEndTime > 0 && v.ListingSaleEndTime < e.Sec() {
			v.State = 1
			v.ListingSaleEndTime = 0
			records[id] = v
			expired = true
		}
	}
	if expired {
		if er = writePrivate(r, InventRecordsKey, records); er != nil {
			return er
		}
	}
	if Get(r, 1333) == 0 {
		r.Set(1333, 1)
	}
	if err = e.saveInventProgress(r, p); err != nil {
		return err
	}
	for _, slot := range e.Config.Tables["InventSlot"] {
		ok, er := e.Check(r, slot["unlock_con"], 0)
		if er != nil {
			return er
		}
		if ok {
			r.Set(Key(8333, slot.N("tid")), true)
		}
	}
	return e.InventRefreshProjects(r)
}

func (e *Engine) InventSnapshot(r *storage.Role) (InventSnapshot, error) {
	out := InventSnapshot{ProjectList: []InventProject{}, InventList: []InventPublic{}}
	if Get(r, Key(2004, 6400)) == 0 {
		return out, nil
	}
	projects, err := readPrivate[map[int64]InventProject](r, InventProjectsKey)
	if err != nil {
		return out, err
	}
	records, err := readPrivate[map[int64]InventPublic](r, InventRecordsKey)
	if err != nil {
		return out, err
	}
	for id, v := range projects {
		if id != v.UID || e.Config.Get("InventProject", v.Tid) == nil {
			return out, Deny("invalid persisted invention project")
		}
		out.ProjectList = append(out.ProjectList, v)
	}
	for id, v := range records {
		if id != v.ID || e.Config.Get("Invent", v.Tid) == nil {
			return out, Deny("invalid persisted invention instance")
		}
		if v.PropList == nil {
			v.PropList = []InventProp{}
		}
		out.InventList = append(out.InventList, v)
	}
	sort.Slice(out.ProjectList, func(i, j int) bool { return out.ProjectList[i].UID < out.ProjectList[j].UID })
	sort.Slice(out.InventList, func(i, j int) bool { return out.InventList[i].ID < out.InventList[j].ID })
	return out, nil
}

func (e *Engine) InventSetLock(r *storage.Role, id int64, locked bool) error {
	if err := e.inventAvailable(r); err != nil {
		return err
	}
	records, err := readPrivate[map[int64]InventPublic](r, InventRecordsKey)
	if err != nil {
		return err
	}
	v, ok := records[id]
	if !ok || v.ID != id || v.State == 3 {
		return Deny("owned invention cannot be locked")
	}
	v.Locked = locked
	records[id] = v
	return writePrivate(r, InventRecordsKey, records)
}
func (e *Engine) InventExpand(r *storage.Role) error {
	if err := e.inventAvailable(r); err != nil {
		return err
	}
	p, err := e.inventProgress(r)
	if err != nil {
		return err
	}
	var item, cost, add int64
	for _, row := range e.Config.Tables["InventWarehouseExpand"] {
		if row.N("times") == p.Expansions {
			item = row.N("cost_item")
			cost = row.N("cost_count")
			add = row.N("add_capacity")
			break
		}
	}
	if item <= 0 || cost <= 0 || add <= 0 || Get(r, 6333) > 10000-add {
		return Deny("invention warehouse expansion limit")
	}
	if err = Spend(r, item, cost); err != nil {
		return err
	}
	r.Set(6333, Get(r, 6333)+add)
	p.Expansions++
	return e.saveInventProgress(r, p)
}
