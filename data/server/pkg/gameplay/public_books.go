package gameplay

import "shiguang/pkg/storage"

// PublicBooks follows the current local (no remote resource-block list) client
// catalogue. conValue must come from the owner, never the viewing role.
func (e *Engine) PublicBooks(r *storage.Role) (map[string]any, error) {
	chapters := map[int64]bool{}
	for _, chapter := range e.Config.Tables["BookChapter"] {
		if err := e.Require(r, chapter["unlock_con"], 0); err == nil {
			chapters[chapter.N("tid")] = true
		} else if !IsRefusal(err) {
			return nil, err
		}
	}
	list := []any{}
	total := int64(0)
	day := e.ServerOpenDay(r)
	for _, row := range e.Config.Tables["Book"] {
		id := row.N("tid")
		lv, star := Get(r, Key(5163, id)), Get(r, Key(6163, id))
		// The client derives 15163 from current (4163) minus initial (3163).
		// Do not trust a stale cached 15163 from a previous client session.
		value := Get(r, Key(4163, id)) - Get(r, Key(3163, id))
		if lv < 0 || star < 0 || value < 0 || value > row.N("max_con") {
			return nil, Deny("invalid persisted book state")
		}
		if chapters[row.N("chapter")] && (lv > 0 || Get(r, Key(13005, row.N("piece"))) > 0 || row.N("unlockDay") <= day) {
			total++
		}
		if lv > 0 {
			list = append(list, map[string]any{"bookTid": id, "lv": lv, "star": star, "conValue": value})
		}
	}
	return map[string]any{"bookInfoList": list, "totalCount": total}, nil
}
