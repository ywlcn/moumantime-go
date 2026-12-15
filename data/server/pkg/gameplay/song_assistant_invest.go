package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SongInvestChange struct {
	Tid    int64 `json:"tid" msgpack:"tid"`
	FromLv int64 `json:"fromLv" msgpack:"fromLv"`
	ToLv   int64 `json:"toLv" msgpack:"toLv"`
}
type SongInvestResult struct {
	CityList  []SongInvestChange `json:"cityList" msgpack:"cityList"`
	CostMoney int64              `json:"costMoney" msgpack:"costMoney"`
}

func (e *Engine) SongAssistantInvest(r *storage.Role) (*SongInvestResult, error) {
	row := e.Config.Get("ButlerFun", 49)
	if row == nil {
		return nil, Deny("song assistant investment unavailable")
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return nil, err
	}
	if Get(r, Key(2004, 5901)) == 0 || Get(r, 6164) != 0 || Get(r, 54164) != 0 {
		return nil, Deny("song assistant investment locked or travelling")
	}
	copyRole := *r
	detachRoleCache(&copyRole)
	copyRole.Attributes = map[string]any{}
	for k, v := range r.Attributes {
		copyRole.Attributes[k] = v
	}
	copyRole.State = map[string]int64{}
	for k, v := range r.State {
		copyRole.State[k] = v
	}
	if err := e.SongRefresh(&copyRole); err != nil {
		return nil, err
	}
	money := Get(&copyRole, Key(13005, 154002))
	out := &SongInvestResult{CityList: []SongInvestChange{}}
	// Deterministic table-order allocation is a local compatibility policy;
	// every step still uses cfg556 conditions, minimum capital and real payment.
	for _, city := range e.Config.Tables["SongCity"] {
		id := city.N("tid")
		if Get(&copyRole, Key(73164, id)) == 0 || (Get(&copyRole, Key(2004, 5915)) == 0 && Get(&copyRole, 2164) != id) {
			continue
		}
		from := Get(&copyRole, Key(9164, id))
		for step := 0; step < 100; step++ {
			_, err := e.SongDevelopment(&copyRole, "invest", gameconfig.Row{"tid": id, "value": int64(1)})
			if err != nil {
				if !IsRefusal(err) {
					return nil, err
				}
				break
			}
		}
		to := Get(&copyRole, Key(9164, id))
		if to > from {
			out.CityList = append(out.CityList, SongInvestChange{id, from, to})
		}
	}
	out.CostMoney = money - Get(&copyRole, Key(13005, 154002))
	if out.CostMoney < 0 {
		return nil, Deny("invalid song investment payment")
	}
	*r = copyRole
	return out, nil
}
