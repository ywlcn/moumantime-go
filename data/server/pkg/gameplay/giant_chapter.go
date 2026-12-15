package gameplay

import "shiguang/pkg/storage"

// Client property graph counts each unlocked Giant once in Giant.chapter;
// levels, skins and inventory copies do not add to this count.
func (e *Engine) GiantChapterCounts(r *storage.Role) map[int64]int64 {
	counts := map[int64]int64{}
	for _, row := range e.Config.Tables["MapType"] {
		counts[row.N("tid")] = 0
	}
	for _, row := range e.Config.Tables["Giant"] {
		if Get(r, Key(1022, row.N("tid"))) != 0 {
			counts[row.N("chapter")]++
		}
	}
	return counts
}
