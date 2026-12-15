package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const MusterArmyActivityID int64 = 843

type musterQuest struct {
	ID       int64           `json:"id" msgpack:"id"`
	Triggers int64           `json:"triggers" msgpack:"triggers"`
	Progress map[int64]int64 `json:"progress" msgpack:"progress"`
	Status   int64           `json:"status" msgpack:"status"`
}
type musterMap struct {
	Type  int64       `json:"type" msgpack:"type"`
	Used  bool        `json:"used" msgpack:"used"`
	Board musterBoard `json:"chessboard" msgpack:"chessboard"`
	Quest musterQuest `json:"quest" msgpack:"quest"`
}
type musterState struct {
	Period, Morale, Draws, EnergyAt int64
	DrawMisses                      int64
	Initialized                     bool
	Maps                            []musterMap
	Boxes, Quests                   []int64
	Optional                        map[int64]int64
}

func musterProgress(progress map[int64]int64) map[int64]int64 {
	if progress == nil {
		progress = map[int64]int64{}
	}
	// Native task cells read every soldier directly and add animation deltas.
	// Missing zeroes leave the initial target unset and later produce NaN.
	for id := int64(1); id <= 12; id++ {
		if _, ok := progress[id]; !ok {
			progress[id] = 0
		}
	}
	return progress
}

func (e *Engine) musterState(r *storage.Role, initialize bool) (musterState, error) {
	st, err := readPrivate[musterState](r, "muster-army:v1")
	if err != nil {
		return st, err
	}
	period, _, _ := e.activityPeriod()
	if st.Period != period {
		st = musterState{Period: period, Initialized: st.Initialized, EnergyAt: st.EnergyAt}
	}
	if st.Boxes == nil {
		st.Boxes = []int64{}
	}
	if st.Quests == nil {
		st.Quests = []int64{}
	}
	if st.Optional == nil {
		st.Optional = map[int64]int64{1: -1}
	}
	for i := range st.Maps {
		st.Maps[i].Quest.Progress = musterProgress(st.Maps[i].Quest.Progress)
	}
	if !initialize {
		return st, nil
	}
	if len(st.Maps) == 0 {
		for mode := int64(1); mode <= 3; mode++ {
			board, er := newMusterBoard()
			if er != nil {
				return st, er
			}
			st.Maps = append(st.Maps, musterMap{mode, mode == 1, board, musterQuest{ID: 101, Status: 1, Progress: musterProgress(nil)}})
		}
	}
	if !st.Initialized {
		if err = e.Grant(r, NewAward(), 135002, 120); err != nil {
			return st, err
		}
		st.Initialized = true
		st.EnergyAt = e.Sec()
	}
	if st.EnergyAt <= 0 {
		st.EnergyAt = e.Sec()
	}
	if current := Get(r, Key(13005, 135002)); current >= 120 {
		st.EnergyAt = e.Sec()
	} else if cycles := (e.Sec() - st.EnergyAt) / 300; cycles > 0 {
		n := cycles
		if n > 120-current {
			n = 120 - current
		}
		if err = e.Grant(r, NewAward(), 135002, n); err != nil {
			return st, err
		}
		st.EnergyAt += cycles * 300
	}
	r.Set(Key(4005, 135002), st.EnergyAt)
	return st, nil
}
func musterLevel(morale int64) int64 {
	level := morale/100 + 1
	if level > 10 {
		level = 10
	}
	return level
}
func musterView(st musterState) map[string]any {
	maps := make([]musterMap, len(st.Maps))
	for i, m := range st.Maps {
		maps[i] = m
		maps[i].Board = musterClientBoard(m.Board, m.Type)
		maps[i].Quest = musterClientQuest(m.Quest, m.Type)
	}
	return map[string]any{"morale": st.Morale, "chessboard": maps, "boxes": st.Boxes, "quests": st.Quests, "optional": st.Optional}
}

// Private state keeps canonical soldiers 1..4; native consumers use tier IDs.
func musterClientSoldier(tile, mode int64) int64 {
	if tile >= 1 && tile <= 4 && mode >= 1 && mode <= 3 {
		return tile + 4*(mode-1)
	}
	return tile
}

func musterClientBoard(board musterBoard, mode int64) musterBoard {
	for y := range board {
		for x := range board[y] {
			board[y][x] = musterClientSoldier(board[y][x], mode)
		}
	}
	return board
}

func musterClientQuest(q musterQuest, mode int64) musterQuest {
	progress := musterProgress(nil)
	for id, n := range q.Progress {
		progress[id] = n
	}
	for id := int64(1); id <= 4; id++ {
		progress[musterClientSoldier(id, mode)] = q.Progress[id]
	}
	q.Progress = progress
	return q
}
func (e *Engine) MusterArmySnapshot(r *storage.Role) (any, error) {
	st, err := e.musterState(r, false)
	return musterView(st), err
}
func (e *Engine) saveMuster(r *storage.Role, st musterState) error {
	if err := writePrivate(r, "muster-army:v1", st); err != nil {
		return err
	}
	r.Set(3149, st.Draws)
	r.Set(4149, st.DrawMisses)
	p, err := e.activityProgress(r, 843)
	if err != nil {
		return err
	}
	p.Score = st.Morale
	p.Progress[1] = st.Morale
	p.Progress[2] = st.Draws
	return saveActivityProgress(r, 843, p)
}
func (e *Engine) MusterArmyProject(r *storage.Role) error {
	if Get(r, Key(2004, 5022)) == 0 {
		return nil
	}
	st, err := e.musterState(r, false)
	if err != nil {
		return err
	}
	if !st.Initialized {
		return nil
	}
	return e.saveMuster(r, st)
}
func (e *Engine) MusterArmy(r *storage.Role, op string, args map[string]int64, choices map[int64]int64) (any, error) {
	if _, err := e.genericDefinition(r, 843); err != nil {
		return nil, err
	}
	if !e.activityOpen() && op != "enter" && op != "claim" {
		return nil, Deny("muster closed")
	}
	st, err := e.musterState(r, true)
	if err != nil {
		return nil, err
	}
	active := 0
	for i, m := range st.Maps {
		if m.Used {
			active = i
		}
	}
	var out any
	switch op {
	case "enter":
		out = musterView(st)
	case "toggle":
		mode := args["type"]
		if mode < 1 || mode > 3 || mode == 2 && st.Morale < 100 || mode == 3 && st.Morale < 300 {
			return nil, Deny("muster mode locked")
		}
		for i := range st.Maps {
			st.Maps[i].Used = st.Maps[i].Type == mode
		}
		out = musterView(st)
	case "tips":
		from, to, soldiers, ok := musterHint(st.Maps[active].Board)
		if !ok {
			return nil, Deny("no legal swap")
		}
		out = map[string]any{"tips": map[string]any{"from": from, "to": to, "soldiers": soldiers}}
	case "claim":
		award := NewAward()
		for level := int64(len(st.Boxes) + 1); level <= musterLevel(st.Morale); level++ {
			if err = e.Grant(r, award, 101000, 1); err != nil {
				return nil, err
			}
			st.Boxes = append(st.Boxes, level)
		}
		if len(award.IDs) == 0 {
			return nil, Deny("no unclaimed level box")
		}
		out = award
	case "drawoptional":
		if len(choices) != 1 {
			return nil, Deny("invalid muster choices")
		}
		index, ok := choices[1]
		if !ok || index < 0 || index >= int64(len(activityRewardPools["muster.choice"])) {
			return nil, Deny("invalid muster option")
		}
		st.Optional[1] = index
		out = musterView(st)
	case "draw":
		n := args["count"]
		if n != 1 && n != e.Config.Constants.N("MUSTER_LOTTERY_BATCH_COUNT") {
			return nil, Deny("invalid muster draw count")
		}
		if st.Optional[1] < 0 || st.Optional[1] >= int64(len(activityRewardPools["muster.choice"])) {
			return nil, Deny("choose reward first")
		}
		if err = Spend(r, 135003, n); err != nil {
			return nil, err
		}
		award := NewAward()
		ids := []int64{}
		for i := int64(0); i < n; i++ {
			row, er := musterChooseDraw(&st)
			if er != nil {
				return nil, er
			}
			item, count := row.Item, row.Count
			if row.Pool != "" {
				prize, er := activityPoolPrize(row.Pool, st.Optional[1])
				if er != nil {
					return nil, er
				}
				item, count = prize.Item, prize.Count
			}
			if err = e.Grant(r, award, item, count); err != nil {
				return nil, err
			}
			if row.ID == 1 {
				st.DrawMisses = 0
			} else {
				st.DrawMisses++
			}
			ids = append(ids, row.ID)
		}
		st.Draws += n
		out = map[string]any{"awardData": award, "drawIdList": ids}
	case "kill":
		fx, fy, tx, ty := args["fromx"], args["fromy"], args["tox"], args["toy"]
		dx, dy := fx-tx, fy-ty
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if args["boom"] != 0 || fx < 0 || fx >= 6 || tx < 0 || tx >= 6 || fy < 0 || fy >= 7 || ty < 0 || ty >= 7 || dx+dy != 1 {
			return nil, Deny("invalid muster swap")
		}
		m := &st.Maps[active]
		board := m.Board
		board[fy][fx], board[ty][tx] = board[ty][tx], board[fy][fx]
		kills := musterMatches(board)
		if len(kills) == 0 {
			return nil, Deny("swap has no matches")
		}
		cost := []int64{1, 10, 30}[active]
		if err = Spend(r, 135002, cost); err != nil {
			return nil, err
		}
		rounds := []any{}
		morale := int64(0)
		if m.Quest.Status != 1 {
			m.Quest = musterQuest{ID: 101, Status: 1, Progress: musterProgress(nil)}
		}
		m.Quest.Triggers++
		for round := 0; len(kills) > 0; round++ {
			if round >= 64 {
				return nil, Deny("cascade limit")
			}
			records := []any{}
			for _, p := range kills {
				tile := board[p.Y][p.X]
				m.Quest.Progress[tile]++
				gain := cost
				morale += gain
				records = append(records, map[string]any{"x": p.X, "y": p.Y, "type": musterClientSoldier(tile, m.Type), "morale": gain})
			}
			board, err = musterDrop(board, kills)
			if err != nil {
				return nil, err
			}
			rounds = append(rounds, map[string]any{"type": int64(1), "rate": int64(1000), "bombs": []any{}, "stages": []any{map[string]any{"kills": records, "bombs": []any{}}}, "chessboard": musterClientBoard(board, m.Type)})
			kills = musterMatches(board)
		}
		if _, _, _, ok := musterHint(board); !ok {
			board, err = newMusterBoard()
			if err != nil {
				return nil, err
			}
			rounds = append(rounds, map[string]any{"type": int64(2), "rate": int64(1000), "bombs": []any{}, "stages": []any{}, "chessboard": musterClientBoard(board, m.Type)})
		}
		done := true
		for tile := int64(1); tile <= 4; tile++ {
			if m.Quest.Progress[tile] < 3 {
				done = false
			}
		}
		if done {
			if err = e.Grant(r, NewAward(), 135003, 1); err != nil {
				return nil, err
			}
			m.Quest.Status = 2
			found := false
			for _, id := range st.Quests {
				if id == 101 {
					found = true
				}
			}
			if !found {
				st.Quests = append(st.Quests, 101)
			}
		} else if m.Quest.Triggers >= 30 {
			m.Quest.Status = 3
		}
		m.Board = board
		st.Morale += morale
		if st.Morale > 9007199254740000 {
			return nil, Deny("muster score overflow")
		}
		out = map[string]any{"kill": map[string]any{"rounds": rounds, "addmorale": morale, "quest": musterClientQuest(m.Quest, m.Type)}}
	default:
		return nil, Deny(fmt.Sprintf("unknown muster operation %s", op))
	}
	if err = e.saveMuster(r, st); err != nil {
		return nil, err
	}
	return out, nil
}
