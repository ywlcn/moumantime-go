package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const SnakeActivityID int64 = 837

type snakeState struct {
	Finished                                                                                              bool
	Period, Day, Chapter, State, Direction, Started, Token, High, DayHigh, Resource, LastDead, LastResult int64
	Claimed                                                                                               map[int64]bool
	Cleared                                                                                               map[int64]bool
}

func snakeDefinition() ActivityDefinition {
	return activityDefinitionByID(837)
}
func snakeParams() []any {
	out := []any{}
	for _, kv := range [][2]string{{"SNAKE_POWER_MAX", "30"}, {"SNAKE_RECOVER_TIME", "600"}, {"SNAKE_REVIVE_ITEM", "129002"}, {"SNAKE_HELMET_ITEM", "129001"}, {"SNAKE_RANDOM_CHAPTER", "278"}, {"SNAKE_KEEP", "1"}, {"SNAKE_TOKEN_KEEP", "1"}, {"SNAKE_POWER_USE", "1:1"}, {"rate1", "0"}, {"rate2", "0"}, {"value1", "0"}, {"value2", "0"}, {"unlockAward1", "0"}, {"unlockAward2", "0"}} {
		out = append(out, map[string]any{"param": kv[0], "value": kv[1]})
	}
	return out
}
func (e *Engine) snakeUnique() any {
	cfg := []any{}
	for id := int64(1); id <= 9; id++ {
		first, food := int64(0), int64(0)
		for _, row := range e.Config.Tables["SnakeChapter"] {
			if row.N("type") != 0 || row.N("map") != id {
				continue
			}
			if first == 0 || row.N("tid") < first {
				first = row.N("tid")
			}
			for _, raw := range row.A("map_block") {
				v, _ := raw.([]any)
				if len(v) == 2 && gameconfig.Number(v[0]) == 1 {
					food += gameconfig.Number(v[1])
				}
			}
		}
		cfg = append(cfg, map[string]any{"id": id, "tid": id, "snake": id, "lengthInit": 1, "lengthMax": 45, "needRes": food, "needChapter": first, "reward": "101000=5"})
	}
	return map[string]any{"evolutionCfgs": cfg}
}
func (e *Engine) snakeState(r *storage.Role) (*snakeState, error) {
	st, err := readPrivate[*snakeState](r, "snake:v1")
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	day := (e.Sec() + 28800) / 86400
	if st == nil || st.Period != period {
		st = &snakeState{Period: period, Day: day, Chapter: 1, Direction: 1, Claimed: map[int64]bool{}, Cleared: map[int64]bool{}}
	}
	if st.Day != day {
		st.Day = day
		st.DayHigh = 0
	}
	if st.Claimed == nil {
		st.Claimed = map[int64]bool{}
	}
	if st.Cleared == nil {
		st.Cleared = map[int64]bool{}
	}
	if st.Chapter < 1 || st.Chapter > 278 || st.State < 0 || st.State > 2 {
		return nil, Deny("invalid snake state")
	}
	return st, nil
}
func (e *Engine) snakeStart(r *storage.Role, st *snakeState) error {
	if err := Spend(r, 129004, 1); err != nil {
		return err
	}
	token, err := randomBelow(9007199254740000)
	if err != nil {
		return err
	}
	st.Token = token + 1
	st.Started = e.Sec()
	st.State = 0
	return nil
}
func (e *Engine) snakeSave(r *storage.Role, st *snakeState) error {
	r.Set(1140, st.Chapter)
	r.Set(2140, st.Direction)
	r.Set(3140, st.State)
	r.Set(8140, st.Chapter)
	r.Set(9140, 837)
	r.Set(10140, st.DayHigh)
	r.Set(11140, st.High)
	r.Set(12140, st.Token)
	r.Set(13140, st.Started)
	r.Set(14140, st.Resource)
	r.Set(19140, st.LastDead)
	r.Set(20140, st.LastResult)
	r.Set(24140, max(Get(r, 24140), st.High))
	r.Set(25140, e.Config.Get("SnakeChapter", st.Chapter).N("map"))
	for id := int64(1); id <= 9; id++ {
		r.Set(Key(15140, id), st.Claimed[id])
	}
	p, err := e.activityProgress(r, 837)
	if err != nil {
		return err
	}
	p.Score = st.High
	p.Joined = true
	if err = saveActivityProgress(r, 837, p); err != nil {
		return err
	}
	return writePrivate(r, "snake:v1", st)
}
func (e *Engine) SnakeProject(r *storage.Role) error {
	if Get(r, Key(2004, 5204)) == 0 {
		return nil
	}
	st, err := e.snakeState(r)
	if err != nil {
		return err
	}
	return e.snakeSave(r, st)
}
func (e *Engine) Snake(r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if _, err := e.genericDefinition(r, 837); err != nil {
		return nil, err
	}
	if op != "enterPanel" && !e.activityOpen() {
		return nil, Deny("snake activity ended")
	}
	if err := e.MiniGameRecoverItem(r); err != nil {
		return nil, err
	}
	st, err := e.snakeState(r)
	if err != nil {
		return nil, err
	}
	var out any = map[string]any{}
	chapter := args.N("chapter")
	if op != "enterPanel" && op != "getEvolutionReward" && chapter != st.Chapter && op != "sweep" {
		return nil, Deny("snake chapter changed")
	}
	switch op {
	case "enterPanel":
	case "playStart":
		if st.State != 0 || st.Started != 0 {
			return nil, Deny("snake already started")
		}
		if err = e.snakeStart(r, st); err != nil {
			return nil, err
		}
	case "playNextChapter":
		if st.State != 1 {
			return nil, Deny("snake does not await energy")
		}
		if err = e.snakeStart(r, st); err != nil {
			return nil, err
		}
	case "playRestart":
		if st.Started == 0 && st.State == 0 {
			return nil, Deny("snake not started")
		}
		st.Finished = false
		st.Chapter = 1
		st.Resource = 0
		st.Direction = 1
		if err = e.snakeStart(r, st); err != nil {
			return nil, err
		}
	case "playRevive":
		if st.State != 2 || st.Finished {
			return nil, Deny("snake is not dead")
		}
		if err = Spend(r, 129002, 1); err != nil {
			return nil, err
		}
		st.State = 0
		st.Started = e.Sec()
		token, er := randomBelow(9007199254740000)
		if er != nil {
			return nil, er
		}
		st.Token = token + 1
	case "playPause", "playResult":
		if st.State != 0 || st.Started <= 0 || args.N("token") != st.Token || e.Sec()-st.Started > 3600 {
			return nil, Deny("snake play token unavailable")
		}
		field := "processInfo"
		if op == "playPause" {
			field = "playInfo"
		}
		info, ok := args[field].(map[string]any)
		if !ok {
			return nil, Deny("snake process required")
		}
		pi := gameconfig.Row(info)
		row := e.Config.Get("SnakeChapter", st.Chapter)
		need := int64(0)
		for _, raw := range row.A("map_block") {
			v, _ := raw.([]any)
			if len(v) == 2 && gameconfig.Number(v[0]) == 1 {
				need = gameconfig.Number(v[1])
			}
		}
		got := pi.N("curGroupValue")
		if got < 0 || got > need || pi.N("reviveGot") != 0 || pi.N("helmetGot") != 0 || pi.N("reviveUse") < 0 || pi.N("reviveUse") > 225 || pi.N("helmetUse") < 0 || pi.N("helmetUse") > 225 {
			return nil, Deny("invalid snake process")
		}
		if op == "playPause" {
			if err = Spend(r, 129002, pi.N("reviveUse")); err != nil {
				return nil, err
			}
			if err = Spend(r, 129001, pi.N("helmetUse")); err != nil {
				return nil, err
			}
			break
		}
		result := args.N("result")
		if result != 0 && result != 1 && result != 2 {
			return nil, Deny("invalid snake result")
		}
		if e.Sec()-st.Started < max(int64(1), row.N("min_pass_time")) {
			return nil, Deny("snake result too early")
		}
		if result == 1 && (got != need || pi.N("direction") < 1 || pi.N("direction") > 4) {
			return nil, Deny("snake gate not reached")
		}
		if err = Spend(r, 129002, pi.N("reviveUse")); err != nil {
			return nil, err
		}
		if err = Spend(r, 129001, pi.N("helmetUse")); err != nil {
			return nil, err
		}
		st.LastResult = st.Chapter
		if result == 1 {
			st.High = max(st.High, st.Chapter)
			st.DayHigh = max(st.DayHigh, st.Chapter)
			st.Resource += need
			st.Cleared[st.Chapter] = true
			st.Direction = pi.N("direction")
			st.Started = 0
			st.Token = 0
			if st.Chapter == 278 {
				st.Finished = true
				st.State = 2
				st.LastDead = 278
			} else {
				st.Chapter++
				st.State = 1
				if Get(r, Key(13005, 129004)) > 0 {
					if err = e.snakeStart(r, st); err != nil {
						return nil, err
					}
				}
			}
		} else {
			st.State = 2
			st.LastDead = st.Chapter
			st.Started = 0
			st.Token = 0
		}
	case "sweep":
		if chapter <= st.Chapter || chapter > st.High || chapter > 278 {
			return nil, Deny("snake sweep needs actual clear history")
		}
		cost := chapter - st.Chapter
		if st.Started == 0 {
			cost++
		}
		if err = Spend(r, 129004, cost); err != nil {
			return nil, err
		}
		st.Chapter = chapter
		st.Resource = 0
		for n := int64(1); n < st.Chapter; n++ {
			for _, raw := range e.Config.Get("SnakeChapter", n).A("map_block") {
				v, _ := raw.([]any)
				if len(v) == 2 && gameconfig.Number(v[0]) == 1 {
					st.Resource += gameconfig.Number(v[1])
				}
			}
		}
		st.State = 0
		st.Started = e.Sec()
		token, er := randomBelow(9007199254740000)
		if er != nil {
			return nil, er
		}
		st.Token = token + 1
		out = NewAward()
	case "getEvolutionReward":
		id := args.N("tid")
		if id < 1 || id > 9 || st.Claimed[id] {
			return nil, Deny("snake evolution unavailable")
		}
		first := int64(0)
		for _, row := range e.Config.Tables["SnakeChapter"] {
			if row.N("type") == 0 && row.N("map") == id && (first == 0 || row.N("tid") < first) {
				first = row.N("tid")
			}
		}
		if st.High < first-1 {
			return nil, Deny("snake evolution not reached")
		}
		award := NewAward()
		if err = e.Grant(r, award, 101000, 5); err != nil {
			return nil, err
		}
		st.Claimed[id] = true
		out = award
	default:
		return nil, Deny(fmt.Sprintf("unsupported snake command %s", op))
	}
	if err = e.snakeSave(r, st); err != nil {
		return nil, err
	}
	return out, nil
}
