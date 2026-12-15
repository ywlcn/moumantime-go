package gameplay

import "shiguang/pkg/storage"

type FeastNotice struct {
	Account string
	Opcode  int
	Data    any
}
type FeastEventState struct {
	Levels  map[int64]int64
	Ends    map[int64]map[int64]int64
	Guests  map[int64]int
	Refresh map[int64]int64
}

func (e *Engine) FeastEventState(w *storage.Role) (FeastEventState, error) {
	s, err := e.feastWorld(w)
	out := FeastEventState{Levels: map[int64]int64{}, Ends: map[int64]map[int64]int64{}, Guests: map[int64]int{}, Refresh: map[int64]int64{}}
	if err != nil {
		return out, err
	}
	for id, m := range s.Members {
		out.Levels[id] = m.Level
		out.Refresh[id] = m.Refresh
		out.Ends[id] = map[int64]int64{}
		for slot, c := range m.Crops {
			out.Ends[id][slot] = c.Cell.End
		}
	}
	for id, b := range s.Banquets {
		out.Guests[id] = len(b.Guests)
	}
	return out, nil
}
func (e *Engine) FeastNotices(w *storage.Role, before FeastEventState) ([]FeastNotice, error) {
	s, err := e.feastWorld(w)
	if err != nil {
		return nil, err
	}
	out := []FeastNotice{}
	for _, id := range feastIDs(s.Members) {
		m := s.Members[id]
		if old := before.Levels[id]; old > 0 && old < m.Level {
			info := []any{}
			for lv := old + 1; lv <= m.Level; lv++ {
				info = append(info, map[string]any{"level": lv, "unlockItems": e.Config.Get("FeastLv", lv).A("unlock_items")})
			}
			out = append(out, FeastNotice{m.Account, 26200705, map[string]any{"infoList": info}})
		}
		slots, ends := []int64{}, []int64{}
		for _, slot := range feastIDs(m.Crops) {
			c := m.Crops[slot]
			if old := before.Ends[id][slot]; old > c.Cell.End {
				slots = append(slots, slot)
				ends = append(ends, c.Cell.End)
			}
		}
		if len(slots) > 0 {
			out = append(out, FeastNotice{m.Account, 26200700, map[string]any{"slotIdList": slots, "finishTimeList": ends}})
		}
		if before.Refresh[id] != m.Refresh {
			out = append(out, FeastNotice{m.Account, 26200704, map[string]any{"orderDataList": m.Orders}})
		}
		if ended := e.feastEnded(s, m); len(ended) > 0 {
			out = append(out, FeastNotice{m.Account, 26200701, map[string]any{"banquetInfoList": ended}})
		}
	}
	for _, id := range feastIDs(s.Banquets) {
		b := s.Banquets[id]
		for i := before.Guests[id]; i < len(b.Guests); i++ {
			out = append(out, FeastNotice{s.Members[b.Owner].Account, 26200702, map[string]any{"banquetIndex": id, "playerId": b.Guests[i]}})
		}
	}
	return out, nil
}
