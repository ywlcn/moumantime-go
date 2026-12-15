package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type teamPveRewardItem struct {
	ID    int64 `json:"id" msgpack:"id"`
	Count int64 `json:"count" msgpack:"count"`
}
type teamPveRewardSlot struct {
	Item    teamPveRewardItem   `json:"item" msgpack:"item"`
	Select  []teamPveRewardItem `json:"select" msgpack:"select"`
	Preview bool                `json:"preview" msgpack:"preview"`
	Star    bool                `json:"star" msgpack:"star"`
}
type teamPveRewardTask struct {
	Storey    int64               `json:"storey" msgpack:"storey"`
	AwardData []teamPveRewardSlot `json:"awardData" msgpack:"awardData"`
}
type teamPveRewardLedger struct {
	Week      int64               `json:"week"`
	Pool      []teamPveRewardItem `json:"pool"`
	Selection map[int64]int64     `json:"selection"`
	Claimed   map[int64]bool      `json:"claimed"`
	Boxes     map[int64]int64     `json:"boxes"`
}

// Original reward-list amounts are server-owned and absent from cfg556.
// Local policy: each configured tenth stage pays one permanent difficulty
// token plus one selected unlocked TeamPveItem; boxes choose uniformly from
// the frozen weekly pool (including the permanent token). Timed difficulty
// decorations are not silently replaced or passed to generic inventory Grant.
func (e *Engine) teamPveRewardLedger(r *storage.Role) (teamPveRewardLedger, error) {
	l, err := readPrivate[teamPveRewardLedger](r, "teamPve:rewards")
	if err != nil {
		return l, err
	}
	week, _ := e.teamPveWeek()
	if l.Week == week && l.Pool != nil {
		return l, nil
	}
	l = teamPveRewardLedger{Week: week, Pool: []teamPveRewardItem{}, Selection: map[int64]int64{}, Claimed: map[int64]bool{}, Boxes: map[int64]int64{}}
	for _, row := range e.Config.Tables["TeamPveItem"] {
		id := row.N("itemTid")
		item := e.Config.Get("Item", id)
		if Get(r, Key(2004, row.N("modTid"))) == 0 || item == nil {
			continue
		}
		if item.N("duration_time") != 0 || item.B("only_get_once") {
			return l, Deny("team pve selection item requires dedicated grant")
		}
		l.Pool = append(l.Pool, teamPveRewardItem{id, 1})
	}
	sort.Slice(l.Pool, func(i, j int) bool { return l.Pool[i].ID < l.Pool[j].ID })
	return l, nil
}
func (e *Engine) teamPveMilestones(r *storage.Role) []int64 {
	ids := []int64{}
	for _, row := range e.Config.Tables["TeamPve"] {
		if row.N("difficulty") == Get(r, 3301) && row.N("level")%10 == 0 {
			ids = append(ids, row.N("level"))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
func (e *Engine) teamPvePermanentReward(r *storage.Role) (teamPveRewardItem, error) {
	row := e.Config.Get("TeamPveDifficulty", Get(r, 3301))
	for i, raw := range row.A("award") {
		id := gameconfig.Number(raw)
		item := e.Config.Get("Item", id)
		if item != nil && item.N("duration_time") == 0 && !item.B("only_get_once") {
			counts := row.A("award_count")
			if i >= len(counts) || gameconfig.Number(counts[i]) < 1 {
				return teamPveRewardItem{}, Deny("team pve reward count missing")
			}
			return teamPveRewardItem{id, gameconfig.Number(counts[i])}, nil
		}
	}
	return teamPveRewardItem{}, Deny("team pve permanent reward missing")
}
func (e *Engine) TeamPveRewardCommand(r *storage.Role, op string, args gameconfig.Row) (any, error) {
	e.TeamPveDaily(r)
	if Get(r, Key(2004, 6015)) == 0 || Get(r, 3301) == 0 || Get(r, 5301) == 0 {
		return nil, Deny("team pve reward period unavailable")
	}
	l, err := e.teamPveRewardLedger(r)
	if err != nil {
		return nil, err
	}
	fixed, err := e.teamPvePermanentReward(r)
	if err != nil {
		return nil, err
	}
	milestones := e.teamPveMilestones(r)
	choice := func(stage int64) (teamPveRewardItem, bool) {
		for _, item := range l.Pool {
			if item.ID == l.Selection[stage] {
				return item, true
			}
		}
		if len(l.Pool) > 0 {
			return l.Pool[0], true
		}
		return teamPveRewardItem{}, false
	}
	var result any
	switch op {
	case "taskRewardList":
		list := []teamPveRewardTask{}
		for _, stage := range milestones {
			slots := []teamPveRewardSlot{{Item: fixed, Select: []teamPveRewardItem{}, Preview: true}}
			if selected, ok := choice(stage); ok {
				slots = append(slots, teamPveRewardSlot{Item: selected, Select: append([]teamPveRewardItem{}, l.Pool...)})
			}
			list = append(list, teamPveRewardTask{stage, slots})
		}
		result = map[string]any{"rewardList": list}
	case "reward":
		stage, id := args.N("storey"), args.N("id")
		valid := false
		for _, n := range milestones {
			if n == stage {
				valid = true
			}
		}
		if !valid || l.Claimed[stage] {
			return nil, Deny("team pve milestone selection unavailable")
		}
		found := false
		for _, item := range l.Pool {
			if item.ID == id {
				found = true
			}
		}
		if !found {
			return nil, Deny("team pve selection not offered")
		}
		l.Selection[stage] = id
		r.Set(Key(10301, stage), id)
		result = map[string]any{}
	case "gainStoreyAward":
		a := NewAward()
		claimed := 0
		for _, stage := range milestones {
			if stage > Get(r, 6301) || l.Claimed[stage] {
				continue
			}
			if err = e.Grant(r, a, fixed.ID, fixed.Count); err != nil {
				return nil, err
			}
			if selected, ok := choice(stage); ok {
				if err = e.Grant(r, a, selected.ID, selected.Count); err != nil {
					return nil, err
				}
			}
			l.Claimed[stage] = true
			r.Set(Key(9301, stage), 1)
			claimed++
		}
		if claimed == 0 {
			return nil, Deny("no earned team pve milestone reward")
		}
		result = map[string]any{"award": a}
	case "boxRewardList", "boxReward":
		pool := append([]teamPveRewardItem{fixed}, l.Pool...)
		if op == "boxRewardList" {
			list := []map[string]any{}
			for _, item := range pool {
				list = append(list, map[string]any{"item": item, "star": e.Config.Get("Item", item.ID).N("quality") >= 5})
			}
			result = map[string]any{"rewardList": list}
			break
		}
		id := args.N("tid")
		box := e.Config.Get("TeamPveBox", id)
		if box == nil || box.N("difficulty") > Get(r, 3301) || box.N("level") > Get(r, 6301) || l.Boxes[id] > 0 {
			return nil, Deny("team pve box not earned or already claimed")
		}
		choices := []gameconfig.Row{}
		for i := range pool {
			choices = append(choices, gameconfig.Row{"tid": int64(i + 1), "weight": int64(1)})
		}
		picked, err := weightedSea(choices)
		if err != nil {
			return nil, err
		}
		index := picked.N("tid")
		item := pool[index-1]
		a := NewAward()
		if err = e.Grant(r, a, item.ID, item.Count); err != nil {
			return nil, err
		}
		l.Boxes[id] = index
		r.Set(Key(12301, id), index)
		result = map[string]any{"award": a, "star": e.Config.Get("Item", item.ID).N("quality") >= 5}
	default:
		return nil, Deny("unsupported team pve reward operation")
	}
	return result, writePrivate(r, "teamPve:rewards", l)
}
