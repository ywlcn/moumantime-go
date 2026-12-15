package gameplay

import "shiguang/pkg/storage"

// Expiry timestamps are kept as history. Only the currently selected appearance
// changes. Default selection is a local compatibility rule: earliest eligible
// age appearance for this sex, or zero for categories with no default.
func (e *Engine) ExpireDecorations(r *storage.Role) {
	for _, spec := range []struct {
		table         string
		field, expiry int64
	}{
		{"LeaderHead", 4003, 21003}, {"LeaderBorder", 5003, 22003}, {"LeaderBubble", 8003, 23003},
		{"LeaderBadge", 10003, 29003}, {"LeaderTitle", 6003, 12003}, {"LeaderFigure", 3003, 20003},
	} {
		id := Get(r, spec.field)
		row := e.Config.Get(spec.table, id)
		end := Get(r, Key(spec.expiry, id))
		if row == nil || row.N("need") != 0 || end <= 0 || end >= e.Sec() {
			continue
		}
		fallback, age := int64(0), int64(1<<62)
		for _, candidate := range e.Config.Tables[spec.table] {
			if candidate.N("need") != 1 || candidate.N("param") > Get(r, 1007) {
				continue
			}
			if sex := candidate.N("sex"); sex != 0 && sex != Get(r, 9003) {
				continue
			}
			if candidate.N("param") < age || candidate.N("param") == age && candidate.N("tid") < fallback {
				fallback, age = candidate.N("tid"), candidate.N("param")
			}
		}
		r.Set(spec.field, fallback)
	}
}
