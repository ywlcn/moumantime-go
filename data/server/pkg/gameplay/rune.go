package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const RuneStateKey = "rune:instances"

type RuneProp struct {
	Tid          int64 `json:"tid" msgpack:"tid"`
	Value        int64 `json:"value" msgpack:"value"`
	ReplaceValue int64 `json:"replaceValue,omitempty" msgpack:"replaceValue,omitempty"`
}
type RuneStoneInfo struct {
	ID       int64      `json:"id" msgpack:"id"`
	Tid      int64      `json:"tid" msgpack:"tid"`
	Box      int64      `json:"box" msgpack:"box"`
	Pos      int64      `json:"pos" msgpack:"pos"`
	Lock     bool       `json:"lock" msgpack:"lock"`
	PropList []RuneProp `json:"propList" msgpack:"propList"`
}
type RuneBoxInfo struct {
	Tid     int64   `json:"tid" msgpack:"tid"`
	Unlocks []int64 `json:"unlocks" msgpack:"unlocks"`
	Totem   int64   `json:"totem" msgpack:"totem"`
}
type RuneCompoundInfo struct {
	PropCnt    int64 `json:"propCnt" msgpack:"propCnt"`
	RandTid    int64 `json:"randTid" msgpack:"randTid"`
	QueueIdx   int64 `json:"queueIdx" msgpack:"queueIdx"`
	RandCnt    int64 `json:"randCnt" msgpack:"randCnt"`
	SuccessCnt int64 `json:"successCnt" msgpack:"successCnt"`
}
type RuneData struct {
	Boxes      []RuneBoxInfo      `json:"boxes" msgpack:"boxes"`
	Stones     []RuneStoneInfo    `json:"stones" msgpack:"stones"`
	MaxStoneID int64              `json:"maxStoneId" msgpack:"maxStoneId"`
	Compounds  []RuneCompoundInfo `json:"compounds" msgpack:"compounds"`
}
type RuneCompoundResult struct {
	CostList      []int64         `json:"costList" msgpack:"costList"`
	NewStoneList  []RuneStoneInfo `json:"newStoneList" msgpack:"newStoneList"`
	CompoundTimes int64           `json:"compoundTimes" msgpack:"compoundTimes"`
}

func (e *Engine) RuneSnapshot(r *storage.Role) (RuneData, error) {
	d, err := readPrivate[RuneData](r, RuneStateKey)
	if d.Boxes == nil {
		d.Boxes = []RuneBoxInfo{}
	}
	if d.Stones == nil {
		d.Stones = []RuneStoneInfo{}
	}
	if d.Compounds == nil {
		d.Compounds = []RuneCompoundInfo{}
	}
	if err != nil {
		return d, err
	}
	if len(d.Stones) > 1000 || d.MaxStoneID < 0 || d.MaxStoneID > 90071992547 {
		return d, Deny("invalid rune inventory")
	}
	seen := map[int64]bool{}
	for _, stone := range d.Stones {
		shape := e.Config.Get("RuneStone", stone.Tid).A("shape")
		if stone.ID <= 0 || stone.ID > d.MaxStoneID || seen[stone.ID] || len(shape) == 0 || len(shape) != len(stone.PropList) {
			return d, Deny("invalid rune instance")
		}
		seen[stone.ID] = true
		for _, p := range stone.PropList {
			if e.Config.Get("RuneStonePiece", p.Tid) == nil || p.Value < 1 || p.Value > 100 || p.ReplaceValue < 0 || p.ReplaceValue > 100 {
				return d, Deny("invalid rune property")
			}
		}
	}
	return d, nil
}
func runeBox(d *RuneData, id int64) *RuneBoxInfo {
	for i := range d.Boxes {
		if d.Boxes[i].Tid == id {
			return &d.Boxes[i]
		}
	}
	return nil
}
func runeStone(d *RuneData, id int64) *RuneStoneInfo {
	for i := range d.Stones {
		if d.Stones[i].ID == id {
			return &d.Stones[i]
		}
	}
	return nil
}
func runeContains(list []int64, id int64) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}
func runeContainsAny(list []any, id int64) bool {
	for _, value := range list {
		if gameconfig.Number(value) == id {
			return true
		}
	}
	return false
}
func (e *Engine) runeTiles(box int64, count int) gameconfig.Row {
	for _, row := range e.Config.Tables["RuneTiledUnlock"] {
		if row.N("rune_box") == box && row.N("unlock_count") == int64(count) {
			return row
		}
	}
	return nil
}
func (e *Engine) runeSave(r *storage.Role, d RuneData) error {
	for key := range r.Attributes {
		id, err := strconv.ParseInt(key, 10, 64)
		if err == nil && id%100000 == 1121 {
			r.Set(id, 0)
		}
	}
	for _, stone := range d.Stones {
		r.Set(Key(1121, stone.ID), stone.Tid)
	}
	if len(d.Stones) > 0 {
		r.Set(5121, true)
	}
	return writePrivate(r, RuneStateKey, d)
}
func (e *Engine) RuneSync(r *storage.Role) error {
	if len(r.Data[RuneStateKey]) == 0 {
		return nil
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	return e.runeSave(r, d)
}
func (e *Engine) RuneBoxUnlockedCount(r *storage.Role, id int64) (int64, error) {
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return 0, err
	}
	if b := runeBox(&d, id); b != nil {
		return int64(len(b.Unlocks)), nil
	}
	return 0, nil
}
func (e *Engine) runeRequire(r *storage.Role) error {
	if Get(r, Key(2004, 2047)) == 0 {
		return Deny("runes locked")
	}
	return nil
}

func (e *Engine) GrantRuneStone(r *storage.Role, a *Award, tid, count int64) error {
	shape := e.Config.Get("RuneStone", tid).A("shape")
	if len(shape) < 1 || len(shape) > 4 || count < 0 || count > 1000 {
		return Deny("invalid rune reward")
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	if int64(len(d.Stones))+count > e.Config.Constants.N("RUNE_STONE_BAG_LIMIT") {
		return Deny("rune inventory full")
	}
	for i := int64(0); i < count; i++ {
		s, err := e.runeCreate(r, &d, tid)
		if err != nil {
			return err
		}
		a.IDs = append(a.IDs, Key(1121, s.ID))
		a.Counts = append(a.Counts, 1)
	}
	return e.runeSave(r, d)
}
func (e *Engine) runeCreate(r *storage.Role, d *RuneData, tid int64) (RuneStoneInfo, error) {
	shape := e.Config.Get("RuneStone", tid).A("shape")
	if len(shape) < 1 || len(shape) > 4 || d.MaxStoneID >= 90071992547 || len(d.Stones) >= 1000 {
		return RuneStoneInfo{}, Deny("rune creation limit")
	}
	d.MaxStoneID++
	s := RuneStoneInfo{ID: d.MaxStoneID, Tid: tid, PropList: []RuneProp{}}
	for range shape {
		piece, err := randomBelow(int64(len(e.Config.Tables["RuneStonePiece"])))
		if err != nil {
			return s, err
		}
		row := e.Config.Tables["RuneStonePiece"][piece]
		if row.N("effect") != 1013 && row.N("effect") != 1113 {
			return s, Deny("unsupported rune effect")
		}
		value, err := e.runeRollValue(len(shape))
		if err != nil {
			return s, err
		}
		s.PropList = append(s.PropList, RuneProp{Tid: row.N("tid"), Value: value})
	}
	d.Stones = append(d.Stones, s)
	if len(shape) == 4 {
		r.Set(2121, Get(r, 2121)+1)
	}
	return s, nil
}
func (e *Engine) runeRollValue(props int) (int64, error) {
	var total int64
	for _, row := range e.Config.Tables["RuneStonePieceValue"] {
		weights := row.A("weight_list")
		if props < 1 || props > len(weights) {
			return 0, Deny("invalid rune value weights")
		}
		w := gameconfig.Number(weights[props-1])
		if w < 0 || total > 9007199254740991-w {
			return 0, Deny("rune value weight overflow")
		}
		total += w
	}
	if total <= 0 {
		return 0, Deny("empty rune value distribution")
	}
	roll, err := randomBelow(total)
	if err != nil {
		return 0, err
	}
	for _, row := range e.Config.Tables["RuneStonePieceValue"] {
		roll -= gameconfig.Number(row.A("weight_list")[props-1])
		if roll < 0 {
			return row.N("value"), nil
		}
	}
	return 0, Deny("rune value distribution missing")
}

func (e *Engine) UnlockRuneBox(r *storage.Role, id int64) error {
	if err := e.runeRequire(r); err != nil {
		return err
	}
	row := e.Config.Get("RuneBox", id)
	if row == nil {
		return Deny("unknown rune box")
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	if runeBox(&d, id) != nil {
		return nil
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return err
	}
	d.Boxes = append(d.Boxes, RuneBoxInfo{Tid: id, Unlocks: []int64{}})
	sort.Slice(d.Boxes, func(i, j int) bool { return d.Boxes[i].Tid < d.Boxes[j].Tid })
	return e.runeSave(r, d)
}
func (e *Engine) UnlockRuneTiled(r *storage.Role, id, tile int64) error {
	if err := e.runeRequire(r); err != nil {
		return err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	b := runeBox(&d, id)
	row := e.Config.Get("RuneBox", id)
	if b == nil || !runeContainsAny(row.A("lock_tiled"), tile) {
		return Deny("rune tile unavailable")
	}
	if runeContains(b.Unlocks, tile) {
		return nil
	}
	next := e.runeTiles(id, len(b.Unlocks)+1)
	if next == nil {
		return Deny("rune tile unlock limit")
	}
	if err := e.Require(r, next["unlock_con"], 0); err != nil {
		return err
	}
	if err := Spend(r, next.N("cost_item"), next.N("cost_num")); err != nil {
		return err
	}
	b.Unlocks = append(b.Unlocks, tile)
	return e.runeSave(r, d)
}

func runeFlip(tile int64) bool { return (tile%10%2 == 0) != (tile/10%2 == 0) }
func (e *Engine) RuneInlayAllowed(d RuneData, stone RuneStoneInfo, box, target int64) bool {
	b := runeBox(&d, box)
	shape := e.Config.Get("RuneStone", stone.Tid).A("shape")
	row := e.Config.Get("RuneBox", box)
	if b == nil || len(shape) == 0 || target < 0 || runeFlip(gameconfig.Number(shape[0])) != runeFlip(target) {
		return false
	}
	occupied := map[int64]bool{}
	count := 0
	for _, s := range d.Stones {
		if s.Box != box || s.ID == stone.ID {
			continue
		}
		count++
		other := e.Config.Get("RuneStone", s.Tid).A("shape")
		if len(other) == 0 {
			return false
		}
		for _, raw := range other {
			occupied[gameconfig.Number(raw)+s.Pos-gameconfig.Number(other[0])] = true
		}
	}
	if count >= int(e.runeTiles(box, len(b.Unlocks)).N("stone_count")) {
		return false
	}
	for _, raw := range shape {
		tile := gameconfig.Number(raw) + target - gameconfig.Number(shape[0])
		if !runeContainsAny(row.A("shape"), tile) || (runeContainsAny(row.A("lock_tiled"), tile) && !runeContains(b.Unlocks, tile)) || occupied[tile] {
			return false
		}
	}
	return true
}
func (e *Engine) InlayRuneStone(r *storage.Role, id, box, target int64) error {
	if err := e.runeRequire(r); err != nil {
		return err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	s := runeStone(&d, id)
	if s == nil || !e.RuneInlayAllowed(d, *s, box, target) {
		return Deny("rune shape, collision or unlock mismatch")
	}
	s.Box, s.Pos = box, target
	return e.runeSave(r, d)
}
func (e *Engine) UnloadRuneStone(r *storage.Role, id int64) error {
	if err := e.runeRequire(r); err != nil {
		return err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	s := runeStone(&d, id)
	if s == nil {
		return Deny("unknown rune stone")
	}
	s.Box, s.Pos = 0, 0
	return e.runeSave(r, d)
}
func (e *Engine) LockRuneStone(r *storage.Role, id int64, lock bool) error {
	if err := e.runeRequire(r); err != nil {
		return err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	s := runeStone(&d, id)
	if s == nil {
		return Deny("unknown rune stone")
	}
	s.Lock = lock
	return e.runeSave(r, d)
}
func (e *Engine) ChangeRuneTotem(r *storage.Role, id, totem int64) error {
	if err := e.runeRequire(r); err != nil {
		return err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	b := runeBox(&d, id)
	if b == nil || !e.Config.Get("RuneBox", id).B("totem") || totem < 0 || totem > 4 {
		return Deny("rune totem unavailable")
	}
	want := totem
	if want == 0 {
		want = -1
	}
	if b.Totem == want {
		return nil
	}
	if totem > 0 {
		limit := e.Config.Get("RuneTotem", totem).N("max_count")
		count := int64(0)
		for _, other := range d.Boxes {
			if other.Totem == totem {
				count++
			}
		}
		if count >= limit {
			return Deny("rune totem count limit")
		}
	}
	if b.Totem != 0 && totem != 0 {
		if err := Spend(r, e.Config.Constants.N("RUNE_TOTEM_CHANG_COST_ITEM"), e.Config.Constants.N("RUNE_TOTEM_CHANG_COST_COUNT")); err != nil {
			return err
		}
	}
	b.Totem = want
	return e.runeSave(r, d)
}

func (e *Engine) RefreshRuneStone(r *storage.Role, id int64) ([]int64, error) {
	if err := e.runeRequire(r); err != nil {
		return nil, err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return nil, err
	}
	s := runeStone(&d, id)
	if s == nil {
		return nil, Deny("unknown rune stone")
	}
	if err := Spend(r, e.Config.Constants.N("RUNE_STONE_REFRESH_COST"), e.Config.Constants.N("RUNE_STONE_REFRESH_COST_COUNT")); err != nil {
		return nil, err
	}
	values := make([]int64, len(s.PropList))
	for i := range s.PropList {
		v, err := e.runeRollValue(len(s.PropList))
		if err != nil {
			return nil, err
		}
		s.PropList[i].ReplaceValue = v
		values[i] = v
	}
	r.Set(4121, Get(r, 4121)+1)
	return values, e.runeSave(r, d)
}
func (e *Engine) ReplaceRuneStoneProp(r *storage.Role, id int64) error {
	if err := e.runeRequire(r); err != nil {
		return err
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return err
	}
	s := runeStone(&d, id)
	if s == nil {
		return Deny("unknown rune stone")
	}
	if len(s.PropList) == 0 {
		return Deny("rune properties missing")
	}
	if s.PropList[0].ReplaceValue == 0 {
		return Deny("rune refresh preview missing")
	}
	for i := range s.PropList {
		if s.PropList[i].ReplaceValue <= 0 {
			return Deny("incomplete rune refresh preview")
		}
		s.PropList[i].Value = s.PropList[i].ReplaceValue
		s.PropList[i].ReplaceValue = 0
	}
	return e.runeSave(r, d)
}
