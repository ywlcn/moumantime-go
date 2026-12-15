package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) schoolButlerRequire(r *storage.Role, id int64) error {
	if Get(r, Key(2004, 3101)) == 0 {
		return Deny("school unavailable")
	}
	row := e.Config.Get("ButlerFun", id)
	if row == nil {
		return Deny("unknown school assistant function")
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return err
	}
	if err := e.Require(r, e.Config.Get("ButlerType", row.N("belong"))["unlock_con"], 0); err != nil {
		return err
	}
	started := Get(r, Key(6161, e.Config.Constants.N("ASSISTANT_VERSION")))
	active := Get(r, 1025) > 0 && Get(r, 1025) >= e.Sec() || started > 0 && started+e.Config.Constants.N("ASSISTANT_TRY_TIME") > e.Sec()
	if !active {
		return Deny("assistant card or trial inactive")
	}
	ran := Get(r, Key(23161, id))
	if ran > 0 && (ran+28800)/86400 == (e.Sec()+28800)/86400 {
		return Deny("school assistant already ran today")
	}
	return nil
}

type SchoolStepChange struct {
	SchoolTid int64 `json:"schoolTid" msgpack:"schoolTid"`
	FromStep  int64 `json:"fromStep" msgpack:"fromStep"`
	EndStep   int64 `json:"endStep" msgpack:"endStep"`
}

func (e *Engine) schoolChildAffordable(r *storage.Role, id int64) bool {
	for _, c := range e.schoolChildren(id) {
		if c.N("unlock_step") > Get(r, Key(2112, id)) {
			continue
		}
		lv := Get(r, Key(3112, c.N("tid")))
		limit, err := e.schoolChildMax(r, c.N("tid"))
		fees := e.Config.Get("SchoolChildLv", c.N("lv_cfg")).A("cost_count")
		if err == nil && lv > 0 && lv < limit && lv <= int64(len(fees)) && gameconfig.Number(fees[lv-1]) <= Get(r, Key(13005, c.N("cost"))) {
			return true
		}
	}
	return false
}

func (e *Engine) SchoolButlerBuildings(r *storage.Role) ([]SchoolStepChange, error) {
	if err := e.schoolButlerRequire(r, 23); err != nil {
		return nil, err
	}
	if err := e.SchoolGrowthSync(r); err != nil {
		return nil, err
	}
	changes := []SchoolStepChange{}
	changed := false
	for _, s := range e.Config.Tables["School"] {
		id := s.N("tid")
		if Get(r, Key(1112, id)) == 0 {
			continue
		}
		from := Get(r, Key(2112, id))
		for tries := 0; tries < 100; tries++ {
			if e.schoolChildAffordable(r, id) {
				if err := e.schoolChildUpgrade(r, id, true, false); err != nil {
					return nil, err
				}
				changed = true
			}
			lv := Get(r, Key(2112, id))
			step := e.schoolStep(id, lv)
			if step == nil || e.schoolStep(id, lv+1) == nil {
				break
			}
			ready := true
			for _, con := range step.A("step_cons") {
				ok, err := e.Check(r, con, 0)
				if err != nil {
					return nil, err
				}
				if !ok {
					ready = false
					break
				}
			}
			costs := step.A("cost_counts")
			for i, item := range e.Config.Constants.A("SCHOOL_STEP_COST_ITEM") {
				if i >= len(costs) || Get(r, Key(13005, gameconfig.Number(item))) < gameconfig.Number(costs[i]) {
					ready = false
				}
			}
			if !ready {
				break
			}
			if err := e.SchoolStepUp(r, id); err != nil {
				return nil, err
			}
			changed = true
		}
		to := Get(r, Key(2112, id))
		if to > from {
			changes = append(changes, SchoolStepChange{id, from, to})
		}
	}
	if !changed {
		return nil, Deny("no affordable school building upgrade")
	}
	r.Set(Key(23161, 23), e.Sec())
	return changes, nil
}

type SchoolStarChange struct {
	FromStar int64 `json:"fromStar" msgpack:"fromStar"`
	ToStar   int64 `json:"toStar" msgpack:"toStar"`
}

func (e *Engine) SchoolButlerStars(r *storage.Role) (SchoolStarChange, error) {
	out := SchoolStarChange{FromStar: Get(r, 6112), ToStar: Get(r, 6112)}
	if err := e.schoolButlerRequire(r, 30); err != nil {
		return out, err
	}
	for tries := 0; tries < len(e.Config.Tables["SchoolStar"]); tries++ {
		lv := Get(r, 6112)
		row := e.Config.Get("SchoolStar", lv)
		if row == nil || e.Config.Get("SchoolStar", lv+1) == nil {
			break
		}
		ready := true
		for _, con := range row.A("unlock_cons") {
			ok, err := e.Check(r, con, 0)
			if err != nil {
				return out, err
			}
			if !ok {
				ready = false
				break
			}
		}
		if !ready {
			break
		}
		if err := e.SchoolStarUp(r); err != nil {
			return out, err
		}
	}
	out.ToStar = Get(r, 6112)
	if out.ToStar == out.FromStar {
		return out, Deny("no school star upgrade available")
	}
	r.Set(Key(23161, 30), e.Sec())
	return out, nil
}

func (e *Engine) schoolNextMission(r *storage.Role) gameconfig.Row {
	last := Get(r, 34112)
	rows := e.Config.Tables["SchoolMission"]
	if last == 0 {
		if len(rows) > 0 {
			return rows[0]
		}
		return nil
	}
	for i, row := range rows {
		if row.N("tid") == last && i+1 < len(rows) {
			return rows[i+1]
		}
	}
	return nil
}

type SchoolMissionChange struct {
	FromNextMission int64    `json:"fromNextMission" msgpack:"fromNextMission"`
	ToNextMission   int64    `json:"toNextMission" msgpack:"toNextMission"`
	AwardData       []*Award `json:"awardData" msgpack:"awardData"`
}

func (e *Engine) SchoolButlerMissions(r *storage.Role) (SchoolMissionChange, error) {
	out := SchoolMissionChange{FromNextMission: e.schoolNextMission(r).N("tid"), AwardData: []*Award{}}
	if err := e.schoolButlerRequire(r, 28); err != nil {
		return out, err
	}
	for tries := 0; tries < len(e.Config.Tables["SchoolMission"]); tries++ {
		row := e.schoolNextMission(r)
		if row == nil {
			break
		}
		type candidate struct{ id, power int64 }
		candidates := []candidate{}
		for _, g := range e.Config.Tables["Giant"] {
			if Get(r, Key(1022, g.N("tid"))) > 0 {
				p, err := e.SchoolMissionPower(r, []int64{g.N("tid")}, row.N("tid"))
				if err != nil {
					return out, err
				}
				candidates = append(candidates, candidate{g.N("tid"), p})
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].power > candidates[j].power })
		ids := []int64{}
		for i := 0; i < len(candidates) && i < int(e.Config.Constants.N("SCHOOL_MISSION_APPOINT_COUNT")); i++ {
			ids = append(ids, candidates[i].id)
		}
		power, err := e.SchoolMissionPower(r, ids, row.N("tid"))
		if err != nil {
			return out, err
		}
		if power < row.N("power") {
			break
		}
		award, err := e.schoolMissionFight(r, ids, false)
		if err != nil {
			return out, err
		}
		out.AwardData = append(out.AwardData, award)
	}
	if len(out.AwardData) == 0 {
		return out, Deny("no school debate can be won")
	}
	out.ToNextMission = e.schoolNextMission(r).N("tid")
	if out.ToNextMission == 0 {
		out.ToNextMission = Get(r, 34112)
	}
	r.Set(Key(23161, 28), e.Sec())
	return out, nil
}
