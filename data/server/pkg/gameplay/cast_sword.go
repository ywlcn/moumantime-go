package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

const CastSwordActivityID int64 = 839

type swordCell struct {
	Level int64 `json:"level" msgpack:"level"`
	Favor int64 `json:"favorHeart" msgpack:"favorHeart"`
}
type swordEntity struct {
	MateFavor int64           `json:"mateFavor" msgpack:"mateFavor"`
	MergeTwo  int64           `json:"mergeTwo" msgpack:"mergeTwo"`
	Paint     [16]swordCell   `json:"paint" msgpack:"paint"`
	Score     int64           `json:"score" msgpack:"score"`
	HighScore int64           `json:"highScore" msgpack:"highScore"`
	Step      int64           `json:"gameStep" msgpack:"gameStep"`
	Mate      int64           `json:"mateId" msgpack:"mateId"`
	Items     map[int64]int64 `json:"itemList" msgpack:"itemList"`
}
type swordState struct {
	Period, High, Mate          int64
	FullMerges, PublishedMerges int64
	Entity                      *swordEntity
	Ended                       bool
}

var swordTools = [3]int64{129001, 129002, 110065}

func castSwordDefinition() ActivityDefinition {
	return activityDefinitionByID(839)
}
func castSwordParams() []any {
	p := map[string]string{"CASTSWORD_STAMINA_LIMIT": "30", "CASTSWORD_ENERGY": "129004", "CASTSWORD_ENERGY_RECOVER": "129003", "CASTSWORD_ENERGY_COST": "1", "CASTSWORD_CHEAT_ITEM": "129001=3|129002=3|110065=3", "CASTSWORD_START_WEIGHT": "1=90|2=10", "CASTSWORD_START_NUM": "2", "CASTSWORD_ORIGIN_WEIGHT": "90", "CASTSWORD_ALGORITHM_SWITCH": "0", "CASTSWORD_ALGORITHM_CONDITION": "0", "REDBAG_CONDITION": "3", "REDBAG_GET_LIMIT_TIME": "3600", "REDBAG_DAILY_LIMIT": "10", "REDBAG_REWARD_PARAM": "101000=5;10", "REDBAG_CONDITION_RESOURCE": "11", "PASS_ADD_RATE": "0"}
	out := []any{}
	for k, v := range p {
		out = append(out, map[string]any{"param": k, "value": v})
	}
	return out
}
func castSwordUnique() any {
	cells := []any{}
	for i := int64(1); i <= 11; i++ {
		cells = append(cells, map[string]any{"id": i, "level": i, "score": int64(1) << i, "destroyed": "1|1|1", "scale": 1000, "flyChat": "0", "itemTid": 110065, "icon": "icons/item/song_sword", "name": "铸剑"})
	}
	return map[string]any{"swordConfigs": cells}
}
func (e *Engine) swordState(r *storage.Role) (*swordState, error) {
	st, err := readPrivate[*swordState](r, "cast-sword:v1")
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if st == nil || st.Period != start {
		st = &swordState{Period: start}
		r.Set(10331, 0)
	}
	return st, nil
}
func swordSpawn(st *swordEntity) error {
	empty := []int{}
	for i, c := range st.Paint {
		if c.Level == 0 {
			empty = append(empty, i)
		}
	}
	if len(empty) == 0 {
		return nil
	}
	idx, err := randomBelow(int64(len(empty)))
	if err != nil {
		return err
	}
	v, err := randomBelow(10)
	if err != nil {
		return err
	}
	level := int64(1)
	if v == 0 {
		level = 2
	}
	favor := int64(0)
	if st.Step%5 == 0 {
		favor = 1
	}
	st.Paint[empty[idx]] = swordCell{level, favor}
	return nil
}
func swordMove(board [16]swordCell, dir int64) ([16]swordCell, int64, int64) {
	var out [16]swordCell
	var score, favor int64
	for line := 0; line < 4; line++ {
		indices := make([]int, 4)
		for j := 0; j < 4; j++ {
			switch dir {
			case 3:
				indices[j] = line*4 + j
			case 1:
				indices[j] = j*4 + line
			case 4:
				indices[j] = line*4 + 3 - j
			case 2:
				indices[j] = (3-j)*4 + line
			}
		}
		values := []swordCell{}
		for _, i := range indices {
			if board[i].Level > 0 {
				values = append(values, board[i])
			}
		}
		merged := []swordCell{}
		for i := 0; i < len(values); i++ {
			c := values[i]
			if i+1 < len(values) && c.Level == values[i+1].Level && c.Level < 11 {
				favor += c.Favor + values[i+1].Favor
				c = swordCell{Level: c.Level + 1}
				score += int64(1) << c.Level
				i++
			}
			merged = append(merged, c)
		}
		for i, c := range merged {
			out[indices[i]] = c
		}
	}
	return out, score, favor
}
func swordDead(st *swordEntity) bool {
	for d := int64(1); d <= 4; d++ {
		next, _, _ := swordMove(st.Paint, d)
		if next != st.Paint {
			return false
		}
	}
	return true
}
func (e *Engine) CastSword(r *storage.Role, op string, args gameconfig.Row, snapshots ...[]*storage.Role) (any, error) {
	if _, err := e.genericDefinition(r, 839); err != nil {
		return nil, err
	}
	if op != "enter" && !e.activityOpen() {
		return nil, Deny("activity ended")
	}
	if err := e.MiniGameRecoverItem(r); err != nil {
		return nil, err
	}
	st, err := e.swordState(r)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	switch op {
	case "enter":
		out = map[string]any{"rank": 0, "highScore": st.High, "mateTid": st.Mate, "entity": st.Entity, "settleMsg": nil}
	case "selectMate":
		id := args.N("mateId")
		if id <= 0 || e.Config.Get("Mate", id) == nil || Get(r, Key(1023, id)) == 0 {
			return nil, Deny("mate unavailable")
		}
		st.Mate = id
		if st.Entity != nil {
			// The native UI can replace a full-affection mate mid-game. Already
			// granted favor stays with its recipient; only future hearts use id.
			st.Entity.Mate = id
		}
	case "start":
		if st.Entity != nil || st.Mate <= 0 || Get(r, Key(1023, st.Mate)) == 0 {
			return nil, Deny("active game or mate unavailable")
		}
		st.Entity = &swordEntity{Mate: st.Mate, HighScore: st.High, Items: map[int64]int64{}}
		if err = swordSpawn(st.Entity); err != nil {
			return nil, err
		}
		if err = swordSpawn(st.Entity); err != nil {
			return nil, err
		}
		st.Ended = false
		out = map[string]any{"rank": 0, "highScore": st.High, "entity": st.Entity}
	case "move", "useItem":
		g := st.Entity
		if g == nil || st.Ended && op == "move" {
			return nil, Deny("no active sword board")
		}
		if g.Step >= 100000 {
			return nil, Deny("sword move limit")
		}
		var favor int64
		if op == "move" {
			dir := args.N("direction")
			if dir < 1 || dir > 4 {
				return nil, Deny("invalid direction")
			}
			board, gain, f := swordMove(g.Paint, dir)
			if board == g.Paint {
				return nil, Deny("direction cannot move")
			}
			if err = Spend(r, 129004, 1); err != nil {
				return nil, err
			}
			onesBefore, onesAfter := int64(0), int64(0)
			for i := range board {
				if g.Paint[i].Level == 1 {
					onesBefore++
				}
				if board[i].Level == 1 {
					onesAfter++
				}
			}
			g.MergeTwo += (onesBefore - onesAfter) / 2
			r.Set(10331, max(Get(r, 10331), g.MergeTwo))
			fullBefore, fullAfter := int64(0), int64(0)
			for i := range board {
				if g.Paint[i].Level == 11 {
					fullBefore++
				}
				if board[i].Level == 11 {
					fullAfter++
				}
			}
			st.FullMerges += max(0, fullAfter-fullBefore)
			g.Paint = board
			g.Score += gain
			favor = f
			g.Step++
			if err = swordSpawn(g); err != nil {
				return nil, err
			}
		} else {
			tid := args.N("propId")
			idx := -1
			for i, id := range swordTools {
				if tid == id {
					idx = i
				}
			}
			if idx < 0 || args.N("num") != 1 || g.Items[tid] >= 3 {
				return nil, Deny("invalid sword tool")
			}
			param, _ := args["param"].(string)
			parts := strings.Split(param, "|")
			need := 1
			if idx == 1 {
				need = 2
			}
			if len(parts) != need {
				return nil, Deny("invalid tool coordinates")
			}
			pos := []int{}
			for _, p := range parts {
				n, er := strconv.Atoi(p)
				if er != nil || n < 0 || n >= 16 || g.Paint[n].Level == 0 {
					return nil, Deny("invalid tool target")
				}
				pos = append(pos, n)
			}
			if idx == 1 && pos[0] == pos[1] || idx == 2 && g.Paint[pos[0]].Level >= 11 {
				return nil, Deny("invalid tool operation")
			}
			if err = Spend(r, tid, 1); err != nil {
				return nil, err
			}
			for _, p := range pos {
				favor += g.Paint[p].Favor
				g.Paint[p].Favor = 0
			}
			switch idx {
			case 0:
				g.Paint[pos[0]] = swordCell{}
			case 1:
				g.Paint[pos[0]], g.Paint[pos[1]] = g.Paint[pos[1]], g.Paint[pos[0]]
			case 2:
				g.Paint[pos[0]].Level++
				g.Score += int64(1) << g.Paint[pos[0]].Level
			}
			g.Items[tid]++
			g.Step++
		}
		if favor > 0 {
			g.MateFavor += favor
			r.Set(Key(2023, g.Mate), Get(r, Key(2023, g.Mate))+favor)
			if err = e.MateDerived(r); err != nil {
				return nil, err
			}
		}
		st.High = max(st.High, g.Score)
		g.HighScore = st.High
		st.Ended = swordDead(g)
		out = map[string]any{"entity": g, "isGameEnd": st.Ended, "newMaxLevelCount": 0}
	case "gameEnd":
		if st.Entity == nil || !swordDead(st.Entity) {
			return nil, Deny("board still playable")
		}
		st.Ended = true
		out = map[string]any{"entity": st.Entity, "isGameEnd": true}
	case "settle":
		if st.Entity == nil || !st.Ended {
			return nil, Deny("board not ended")
		}
		out = map[string]any{"rank": 0, "score": st.Entity.Score, "highScore": st.High, "mateFavor": st.Entity.MateFavor}
		st.Entity = nil
		st.Ended = false
	default:
		return nil, Deny("unsupported sword command")
	}
	r.Set(2331, st.Mate)
	r.Set(5331, st.High)
	r.Set(6331, e.activityOpen())
	r.Set(9331, st.Entity != nil && !st.Ended)
	favor := false
	if st.Entity != nil {
		for _, c := range st.Entity.Paint {
			favor = favor || c.Favor > 0
		}
	}
	r.Set(7331, favor)
	p, err := e.activityProgress(r, 839)
	if err != nil {
		return nil, err
	}
	r.Set(8331, Get(r, 10331) >= 1 && !p.Claim[objectiveKey(1, 0)])
	p.Score = st.High
	p.Joined = true
	if err = saveActivityProgress(r, 839, p); err != nil {
		return nil, err
	}
	if err = writePrivate(r, "cast-sword:v1", st); err != nil {
		return nil, err
	}
	if op == "enter" || op == "start" || op == "settle" {
		var roles []*storage.Role
		if len(snapshots) > 0 {
			roles = snapshots[0]
		}
		rank, er := e.GenericActivityQuery(r, roles, 839, "getRank", map[string]any{"rankTid": int64(2701)})
		if er != nil {
			return nil, er
		}
		out["rank"] = rank.(*RankResult).MyRank
	}
	return out, nil
}

func (e *Engine) CastSwordProject(r *storage.Role) error {
	if Get(r, Key(2004, 8031)) == 0 {
		return nil
	}
	st, err := e.swordState(r)
	if err != nil {
		return err
	}
	r.Set(5331, st.High)
	r.Set(2331, st.Mate)
	p, err := e.activityProgress(r, 839)
	if err != nil {
		return err
	}
	p.Score = st.High
	r.Set(8331, Get(r, 10331) >= 1 && !p.Claim[objectiveKey(1, 0)])
	if err = saveActivityProgress(r, 839, p); err != nil {
		return err
	}
	return writePrivate(r, "cast-sword:v1", st)
}
