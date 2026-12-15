package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
)

type PVPMatch struct {
	RoleID int64 `json:"roleId" msgpack:"roleId"`
	Rank   int64 `json:"rank" msgpack:"rank"`
	Score  int64 `json:"score" msgpack:"score"`
	Power  int64 `json:"fp" msgpack:"fp"`
}
type PVPRecord struct {
	RoleID1   int64         `json:"roleId1" msgpack:"roleId1"`
	RoleID2   int64         `json:"roleId2" msgpack:"roleId2"`
	Win       bool          `json:"win" msgpack:"win"`
	WinScore  int64         `json:"winScore" msgpack:"winScore"`
	LoseScore int64         `json:"loseScore" msgpack:"loseScore"`
	Time      int64         `json:"time" msgpack:"time"`
	Result    battle.Result `json:"result" msgpack:"result"`
}

func (e *Engine) PVPDaily(r *storage.Role) {
	if Get(r, Key(2004, 902)) == 0 {
		return
	}
	syncTaiShanTaskCount(r)
	if Get(r, 1064) == 0 {
		r.Set(1064, e.Config.Constants.N("PVP_INIT_SCORE"))
	}
	if Get(r, 16064) == 0 {
		r.Set(16064, 1)
	}
	day := (e.Sec() + 28800) / 86400
	if state(r)["pvp:day"] == day {
		return
	}
	state(r)["pvp:day"] = day
	for _, k := range []int64{2064, 15064, 18064, 20064} {
		r.Set(k, 0)
	}
	for _, t := range e.Config.Tables["ComTask"] {
		if t.N("lib") == 311 {
			r.Set(Key(27010, t.N("tid")), 1)
			r.Set(Key(26010, t.N("tid")), Get(r, 6064))
		}
	}
}

func (e *Engine) PVPMatches(r *storage.Role, refresh bool) (any, error) {
	if Get(r, Key(2004, 902)) == 0 {
		return nil, Deny("pvp locked")
	}
	e.PVPDaily(r)
	list, err := readPrivate[[]PVPMatch](r, "pvp:matches")
	if err != nil {
		return nil, err
	}
	if refresh {
		if Get(r, 18064) >= e.Config.Constants.N("PVP_FREE_REFRESH_COUNT") {
			if err := Spend(r, 101000, e.Config.Constants.N("PVP_REFRESH_COST")); err != nil {
				return nil, err
			}
		}
		r.Set(18064, Get(r, 18064)+1)
		state(r)["pvp:round"]++
		list = nil
	}
	if len(list) == 0 {
		for i := int64(0); i < e.Config.Constants.N("PVP_MATCH_NUM"); i++ {
			id := (state(r)["pvp:round"]*5+i)%20 + 1
			row := e.Config.Get("TowerMission", id)
			list = append(list, PVPMatch{RoleID: -(id*1000 + 2), Rank: id, Score: e.Config.Constants.N("PVP_INIT_SCORE") + id*10, Power: row.N("power")})
		}
		if err := writePrivate(r, "pvp:matches", list); err != nil {
			return nil, err
		}
	}
	r.Set(10064, e.Sec())
	return map[string]any{"list": list}, nil
}

func (e *Engine) PVPFight(r *storage.Role, target int64) (any, error) {
	if Get(r, Key(2004, 902)) == 0 {
		return nil, Deny("pvp locked")
	}
	e.PVPDaily(r)
	list, err := readPrivate[[]PVPMatch](r, "pvp:matches")
	if err != nil {
		return nil, err
	}
	idx := -1
	for i, v := range list {
		if v.RoleID == target {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, Deny("opponent is not in current match list")
	}
	if Get(r, 20064) >= e.Config.Constants.N("PVP_FREE_COUNT") {
		if err := Spend(r, e.Config.Constants.N("PVP_FIGHT_COST_ITEM"), 1); err != nil {
			return nil, err
		}
	}
	row := e.Config.Get("TowerMission", (-target-2)/1000)
	own, enemy, err := e.towerTeams(r, row, 0, false)
	if err != nil {
		return nil, err
	}
	state(r)["pvp:attempt"]++
	result, err := battle.Run(e.Config, own, enemy, r.ID^target^state(r)["pvp:attempt"])
	if err != nil {
		return nil, err
	}
	award := NewAward()
	gain := int64(0)
	if result.Win {
		gain = 10
		for _, reward := range e.Config.Tables["PVPReward"] {
			if reward.N("type") == 2 {
				if err := e.grantLists(r, award, reward.A("item"), reward.A("count")); err != nil {
					return nil, err
				}
			}
		}
		r.Set(11064, Get(r, 11064)+1)
	}
	for _, key := range []int64{2064, 6064, 20064} {
		r.Set(key, Get(r, key)+1)
	}
	syncTaiShanTaskCount(r)
	r.Set(1064, Get(r, 1064)+gain)
	r.Set(9064, e.Sec())
	r.Set(4064, gain)
	record := PVPRecord{RoleID1: r.ID, RoleID2: target, Win: result.Win, WinScore: gain, LoseScore: gain * e.Config.Constants.N("PVP_LOSE_PERCENT") / 1000, Time: e.Sec(), Result: result}
	records, err := readPrivate[[]PVPRecord](r, "pvp:records")
	if err != nil {
		return nil, err
	}
	records = append(records, record)
	limit := int(e.Config.Constants.N("PVP_FIGHT_RECORD_LIMIT"))
	if limit > 0 && len(records) > limit {
		records = records[len(records)-limit:]
	}
	if err := writePrivate(r, "pvp:records", records); err != nil {
		return nil, err
	}
	list = append(list[:idx], list[idx+1:]...)
	if err := writePrivate(r, "pvp:matches", list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		state(r)["pvp:round"]++
	}
	return map[string]any{"result": result, "record": record, "award": award}, nil
}

// The current client routes Tai Shan to PVP, while legacy story tasks (e.g.
// ComTask 10801) still watch CLIMB_FIGHT_COUNT. Project only new, persisted
// PVP attempts, retaining any real challenges completed through old Climb.
func syncTaiShanTaskCount(r *storage.Role) {
	const marker = "pvp:legacy-climb-count"
	total := Get(r, 6064)
	applied := state(r)[marker]
	if total > applied {
		r.Set(10036, Get(r, 10036)+total-applied)
		state(r)[marker] = total
	}
}

func (e *Engine) PVPRecords(r *storage.Role) (any, error) {
	v, err := readPrivate[[]PVPRecord](r, "pvp:records")
	if v == nil {
		v = []PVPRecord{}
	}
	return map[string]any{"list": v}, err
}
