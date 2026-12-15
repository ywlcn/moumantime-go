package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

func (e *Engine) AutoAppoint(r *storage.Role, remove bool, giants, envoys map[int64]int64) error {
	if len(giants)+len(envoys) > 500 {
		return Deny("too many appointments")
	}
	// Validate the final layout before changing any assignment. Client-supplied
	// ranking is advisory; ownership, capacity and relation limits are authoritative.
	used := map[int64]int64{}
	for id, build := range giants {
		if id >= 1000000 || e.Config.Get("Giant", id) == nil || Get(r, Key(1022, id)) == 0 {
			return Deny("giant not owned")
		}
		used[build]++
	}
	for _, build := range envoys {
		used[build]++
	}
	for build, count := range used {
		b := e.Config.Get("Build", build)
		if b == nil || b.N("type") != 2 || Get(r, Key(3020, build)) == 0 {
			return Deny("appointment building locked")
		}
		var seats int64
		for _, row := range e.Config.Tables["BuildSeat"] {
			if row.N("build") == build && Get(r, Key(11020, row.N("tid"))) > 0 {
				seats++
			}
		}
		if count > seats {
			return Deny("building appointment seats full")
		}
	}
	if remove && (len(giants) > 0 || len(envoys) > 0) {
		return Deny("remove cannot include appointments")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	for raw := range r.Attributes {
		key, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && key%100000 == 14022 {
			r.Set(key, 0)
		}
	}
	for id, build := range giants {
		r.Set(Key(14022, id), build)
	}
	ids := make([]int64, 0, len(envoys))
	for id := range envoys {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if err := e.AppointEmbassy(r, id, envoys[id]); err != nil {
			return err
		}
	}
	return nil
}
