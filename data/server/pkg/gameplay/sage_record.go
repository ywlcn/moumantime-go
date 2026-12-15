package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SagePublicRecord struct {
	Tid    int64
	RoleID int64
	At     int64
	Power  int64
	Title  int64
	Expiry int64
}

func (e *Engine) SageRecords(r *storage.Role, actual []*storage.Role, op string, tid, count int64, params []int64) (any, error) {
	if Get(r, Key(2004, 931)) == 0 {
		return nil, Deny("sage records locked")
	}
	history, err := ReadSageTitleHistory(r)
	if err != nil {
		return nil, err
	}
	records := map[int64][]SagePublicRecord{}
	roles := map[int64]*storage.Role{r.ID: r}
	for _, p := range actual {
		if p.ID != r.ID && Get(p, 1061) == Get(r, 1061) {
			roles[p.ID] = p
		}
	}
	for _, p := range roles {
		h, er := ReadSageTitleHistory(p)
		if er != nil {
			return nil, er
		}
		for title, list := range h.Titles {
			row := e.Config.Get("LeaderTitle", title)
			if row == nil || row.N("sage_record") == 0 {
				continue
			}
			record := row.N("sage_record")
			for _, entry := range list {
				records[record] = append(records[record], SagePublicRecord{Tid: record, RoleID: p.ID, At: entry.GainTime, Power: Get(p, 62099), Title: title, Expiry: Get(p, Key(12003, title))})
			}
		}
	}
	for _, row := range e.Config.Tables["SageRecord"] {
		key := row.N("tid")
		list := records[key]
		sort.Slice(list, func(i, j int) bool {
			if list[i].At == list[j].At {
				return list[i].RoleID < list[j].RoleID
			}
			return list[i].At > list[j].At
		})
		maxCount := e.Config.Constants.N("SAGE_RECORD_MAX_COUNT")
		if int64(len(list)) > maxCount {
			list = list[:maxCount]
		}
		records[key] = list
		r.Set(Key(4061, key), int64(len(list)))
		latest := int64(0)
		if len(list) > 0 {
			latest = list[0].At
		}
		r.Set(Key(5061, key), latest)
	}
	switch op {
	case "getGainTitleInfos":
		out := map[string]any{}
		for title, list := range history.Titles {
			out[fmt.Sprint(title)] = list
		}
		return out, nil
	case "getGainTitleInfo":
		if e.Config.Get("LeaderTitle", tid) == nil {
			return nil, Deny("unknown title")
		}
		list := history.Titles[tid]
		if list == nil {
			list = []SageTitleAcquisition{}
		}
		return list, nil
	case "getSageRecord":
		if e.Config.Get("SageRecord", tid) == nil || count < 1 || count > 10000 {
			return nil, Deny("invalid sage record query")
		}
		list := records[tid]
		if int64(len(list)) > count {
			list = list[:count]
		}
		out := []any{}
		for _, v := range list {
			out = append(out, map[string]any{"args": []int64{v.Tid, v.RoleID, v.At}})
		}
		return out, nil
	case "getSageRoleRecord":
		ids := []int64{}
		for _, key := range params {
			if e.Config.Get("SageRecord", key) == nil {
				return nil, Deny("unknown sage record")
			}
			id, power := int64(0), int64(-1)
			for _, v := range records[key] {
				if v.Expiry > e.Sec() && (v.Power > power || v.Power == power && (id == 0 || v.RoleID < id)) {
					id, power = v.RoleID, v.Power
				}
			}
			ids = append(ids, id)
		}
		return map[string]any{"rids": ids}, nil
	case "dailyLike", "newLike":
		amount := e.Config.Constants.N("SAGE_RECORD_DAILY_LIKE")
		if op == "dailyLike" {
			any := false
			for _, list := range records {
				if len(list) > 0 {
					any = true
					break
				}
			}
			if !any {
				return nil, Deny("no real sage records")
			}
			if (Get(r, 1062)+28800)/86400 == (e.Sec()+28800)/86400 {
				return nil, Deny("sage daily like received")
			}
			r.Set(1062, e.Sec())
		} else {
			row := e.Config.Get("SageRecord", tid)
			if row == nil || len(records[tid]) == 0 {
				return nil, Deny("sage record unavailable")
			}
			if Get(r, Key(2062, tid))+e.Config.Constants.N("SAGE_RECORD_NEW_LIKE_CD") >= e.Sec() || records[tid][0].At+e.Config.Constants.N("SAGE_RECORD_NEW_TIME") < e.Sec() {
				return nil, Deny("sage new like unavailable")
			}
			amount = row.N("new_like_count")
			r.Set(Key(2062, tid), e.Sec())
		}
		a := NewAward()
		if err = e.Grant(r, a, 101000, amount); err != nil {
			return nil, err
		}
		r.Set(6062, Get(r, 6062)+1)
		return a, nil
	case "titleRewardReceive":
		row := e.Config.Get("LeaderTitle", tid)
		if row == nil || row.N("sage_record") == 0 {
			return nil, Deny("unknown sage title")
		}
		n := int64(len(history.Titles[tid])) - Get(r, Key(8062, tid))
		if n <= 0 {
			return nil, Deny("no unclaimed actual title awards")
		}
		a := NewAward()
		if err = e.sageGrantConfigured(r, a, row.A("reward_item"), row.A("reward_value"), n); err != nil {
			return nil, err
		}
		r.Set(Key(8062, tid), int64(len(history.Titles[tid])))
		r.Set(Key(7062, tid), 0)
		return a, nil
	case "gainHonorAchieve":
		task := e.Config.Get("HonoursAchieveTask", tid)
		if task == nil {
			return nil, Deny("unknown honours achievement")
		}
		kind := task.N("type")
		previous := Get(r, Key(5062, kind))
		prior := int64(0)
		if previous != 0 {
			row := e.Config.Get("HonoursAchieveTask", previous)
			if row == nil {
				return nil, Deny("invalid prior honour")
			}
			prior = row.N("index")
		}
		if task.N("index") != prior+1 {
			return nil, Deny("honour already claimed or out of order")
		}
		typ := e.Config.Get("HonoursAchieveType", kind)
		eligible := int64(0)
		for _, row := range e.Config.Tables["LeaderTitle"] {
			if row.N("type") != typ.N("type") || row.N("sage_record") == 0 {
				continue
			}
			// Native canShowLeaderTitle uses CL_SEASON_ACTIVITY_TITLE, not
			// open_server_round_by_show. This server sends no season title gate.
			eligible++
			if int64(len(history.Titles[row.N("tid")])) < task.N("con") {
				return nil, Deny("actual title collection incomplete")
			}
		}
		if eligible == 0 {
			return nil, Deny("no eligible honours titles")
		}
		a := NewAward()
		if err = e.sageGrantConfigured(r, a, task.A("reward_item"), task.A("reward_value"), 1); err != nil {
			return nil, err
		}
		r.Set(Key(5062, kind), tid)
		return a, nil
	}
	return nil, Deny("unknown sage record operation")
}

func (e *Engine) sageGrantConfigured(r *storage.Role, a *Award, ids, counts []any, n int64) error {
	if len(ids) == 0 || len(ids) != len(counts) {
		return Deny("sage reward configuration unavailable")
	}
	for i, id := range ids {
		if err := e.Grant(r, a, gameconfig.Number(id), gameconfig.Number(counts[i])*n); err != nil {
			return err
		}
	}
	return nil
}
