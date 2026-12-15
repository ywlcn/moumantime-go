package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Batch completion is atomic for eligible results. Pending appointments are
// omitted from dataList so the client does not mark them finished prematurely.
func (e *Engine) MapBatchFinish(r *storage.Role, ids []int64) (any, error) {
	if len(ids) == 0 || len(ids) > 200 {
		return nil, Deny("invalid map event batch")
	}
	allowed := map[int64]bool{}
	for _, pack := range e.Config.Tables["EventPack"] {
		if pack.N("is_butler_finish") != 1 || (pack.N("mod") != 0 && Get(r, Key(2004, pack.N("mod"))) == 0) {
			continue
		}
		for _, raw := range pack.A("event_list") {
			allowed[gameconfig.Number(raw)] = true
		}
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		row := e.Config.Get("MapEvent", id)
		if seen[id] || !allowed[id] || row == nil || e.Config.Get("MapType", row.N("mapType")) == nil || e.Config.Get("MapType", row.N("mapType")).N("map_type") != 0 || Get(r, Key(6010, id)) < 1 {
			return nil, Deny("map event batch contains unavailable event")
		}
		seen[id] = true
	}
	data := []any{}
	for _, id := range ids {
		if Get(r, Key(23010, id)) != 0 || Get(r, Key(6010, id)) == 4 {
			continue
		}
		row := e.Config.Get("MapEvent", id)
		var award *Award
		var err error
		switch row.N("type") {
		case 1:
			award, err = e.MapAward(r, id)
		case 2:
			// Local automatic-choice policy: first configured option and its
			// reward path, after validating the event completion condition.
			if err = e.Require(r, row["finish_con"], 0); err == nil {
				award, err = e.MapChoose(r, id, 0)
			}
		case 3:
			if end := Get(r, Key(17010, id)); end <= 0 || end > e.Sec() {
				continue
			}
			award, err = e.CommitMapAppoint(r, id)
		case 4, 5:
			// These short minigames are on the client's automatic-finish list.
			if err = e.Require(r, row["finish_con"], 0); err == nil {
				award = NewAward()
				items, counts := row.A("award_item"), row.A("award_count")
				if len(items) != len(counts) {
					return nil, Deny("invalid map event reward")
				}
				for i, item := range items {
					if err = e.Grant(r, award, gameconfig.Number(item), gameconfig.Number(counts[i])); err != nil {
						break
					}
				}
				if err == nil {
					r.Set(Key(6010, id), 4)
					r.Set(Key(23010, id), 1)
				}
			}
		default:
			return nil, Deny("unsupported map event batch type")
		}
		if err != nil {
			return nil, err
		}
		data = append(data, map[string]any{"tid": id, "award": award})
	}
	return map[string]any{"dataList": data}, nil
}
