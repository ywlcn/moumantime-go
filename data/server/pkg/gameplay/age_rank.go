package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type AgeArrival struct {
	RoleID     int64 `json:"roleId" msgpack:"roleId"`
	ArriveTime int64 `json:"arriveTime" msgpack:"arriveTime"`
}
type AgeRankLedger struct {
	Lists map[string][]AgeArrival `json:"lists"`
}

func ageListKey(server, age int64) string { return fmt.Sprintf("%d:%d", server, age) }

func (e *Engine) actualAgeArrivals(actor *storage.Role, roles []*storage.Role, age int64) []AgeArrival {
	found := map[int64]AgeArrival{}
	roles = append(append([]*storage.Role(nil), roles...), actor)
	for _, r := range roles {
		at := Get(r, Key(6007, age))
		if r.ID <= 0 || Get(r, 1061) != Get(actor, 1061) || Get(r, Key(2007, age)) == 0 || at <= 0 || at > e.Sec() {
			continue
		}
		found[r.ID] = AgeArrival{RoleID: r.ID, ArriveTime: at}
	}
	list := []AgeArrival{}
	for _, v := range found {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].ArriveTime == list[j].ArriveTime {
			return list[i].RoleID < list[j].RoleID
		}
		return list[i].ArriveTime < list[j].ArriveTime
	})
	return list
}

func projectAgeList(r *storage.Role, age int64, list []AgeArrival) {
	rank := int64(0)
	for i, v := range list {
		if v.RoleID == r.ID {
			rank = int64(i) + 1
		}
	}
	first, at := int64(0), int64(0)
	if len(list) > 0 {
		first = list[0].RoleID
		at = list[0].ArriveTime
	}
	r.Set(Key(7061, age), first)
	r.Set(Key(8061, age), at)
	r.Set(Key(10061, age), len(list))
	r.Set(Key(7007, age), rank)
}

// Startup/read-only preview derives only saved arrival times from actual roles.
// Prize claims use the serialized durable ledger below to keep limited places
// stable when multiple roles reach an age in the same second.
func (e *Engine) ProjectAgeRankSnapshot(r *storage.Role, roles []*storage.Role) {
	for _, row := range e.Config.Tables["Age"] {
		if !row.B("ignore_rank") {
			id := row.N("tid")
			projectAgeList(r, id, e.actualAgeArrivals(r, roles, id))
		}
	}
}

func (e *Engine) AgeRankCommand(shared, actor *storage.Role, roles []*storage.Role, age int64, op string) (any, error) {
	row := e.Config.Get("Age", age)
	if row == nil || row.B("ignore_rank") {
		return nil, Deny("age ranking unavailable")
	}
	ledger, err := readPrivate[AgeRankLedger](shared, "age:ranks")
	if err != nil {
		return nil, err
	}
	if ledger.Lists == nil {
		ledger.Lists = map[string][]AgeArrival{}
	}
	server := Get(actor, 1061)
	if server <= 0 {
		return nil, Deny("invalid age ranking server")
	}
	for _, row := range e.Config.Tables["Age"] {
		if row.B("ignore_rank") {
			continue
		}
		id := row.N("tid")
		key := ageListKey(server, id)
		list := ledger.Lists[key]
		known := map[int64]bool{}
		for _, v := range list {
			known[v.RoleID] = true
		}
		for _, v := range e.actualAgeArrivals(actor, roles, id) {
			if !known[v.RoleID] {
				list = append(list, v)
				known[v.RoleID] = true
			}
		}
		ledger.Lists[key] = list
		projectAgeList(actor, id, list)
	}
	list := ledger.Lists[ageListKey(server, age)]
	var out any
	switch op {
	case "getAgeRankList":
		limit := row.N("rank_limit_total_count")
		if limit <= 0 {
			limit = int64(len(list))
		}
		out = append([]AgeArrival{}, list[:min(int64(len(list)), limit)]...)
	case "getAgeRankAward", "getAgeRankLimitAward":
		base := int64(4007)
		if op == "getAgeRankLimitAward" {
			base = 8007
		}
		a := NewAward()
		if Get(actor, Key(base, age)) != 0 {
			out = a
			break
		}
		if len(list) == 0 {
			return nil, Deny("no real role has reached this age")
		}
		if op == "getAgeRankLimitAward" {
			rank := Get(actor, Key(7007, age))
			if rank <= 0 || rank > row.N("rank_limit_total_count") {
				return nil, Deny("age limited place unavailable")
			}
			if row.N("rank_limit_award_item") <= 0 || row.N("rank_limit_award_count") <= 0 {
				return nil, Deny("age limited prize unavailable")
			}
			if err = e.Grant(actor, a, row.N("rank_limit_award_item"), row.N("rank_limit_award_count")); err != nil {
				return nil, err
			}
		} else {
			if len(row.A("rank_award_item")) == 0 || len(row.A("rank_award_item")) != len(row.A("rank_award_count")) {
				return nil, Deny("invalid age ranking prize")
			}
			for i, raw := range row.A("rank_award_item") {
				if err = e.Grant(actor, a, gameconfig.Number(raw), gameconfig.Number(row.A("rank_award_count")[i])); err != nil {
					return nil, err
				}
			}
		}
		actor.Set(Key(base, age), true)
		out = a
	default:
		return nil, Deny("unknown age ranking operation")
	}
	if err = writePrivate(shared, "age:ranks", ledger); err != nil {
		return nil, err
	}
	return out, nil
}
