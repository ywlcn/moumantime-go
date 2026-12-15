package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

type RankSummaryInfo struct {
	ActivityID      int64 `json:"activityId" msgpack:"activityId"`
	ActivityType    int64 `json:"activityType" msgpack:"activityType"`
	ActivityEndTime int64 `json:"activityEndTime" msgpack:"activityEndTime"`
	RankType        int64 `json:"rankType" msgpack:"rankType"`
	EntityID        int64 `json:"entityId" msgpack:"entityId"`
	Score           int64 `json:"score" msgpack:"score"`
}
type RankSummaryResult struct {
	SummaryInfoList []RankSummaryInfo `json:"summaryInfoList" msgpack:"summaryInfoList"`
}

// Uses the same committed ActivityProgress scores as GenericActivityQuery.
// Only actually published local activities and their existing supported rank
// types are summarized. Missing participants never become synthetic champions.
func (e *Engine) RankSummary(actor, archive *storage.Role, roles []*storage.Role) (*RankSummaryResult, error) {
	saved, err := readPrivate[map[string]RankSummaryInfo](archive, "rank:summaries")
	if err != nil {
		return nil, err
	}
	if saved == nil {
		saved = map[string]RankSummaryInfo{}
	}
	server := Get(actor, 1061)
	for _, d := range genericActivityDefinitions() {
		if !d.Publish || d.Rank <= 0 || e.Config.Get("Rank", d.Rank) == nil || e.Config.Get("Rank", d.Rank).N("item") != 0 {
			continue
		}
		byPeriod := map[int64]RankSummaryInfo{}
		for _, r := range roles {
			if Get(r, 1061) != server {
				continue
			}
			p, err := readPrivate[*ActivityProgress](r, fmt.Sprintf("activity:%d", d.ID))
			if err != nil {
				return nil, err
			}
			if p == nil || !p.Joined || p.Score <= 0 {
				continue
			}
			end := p.Period + 6*86400
			if end > e.Sec() || end < e.Sec()-7*86400 {
				continue
			}
			old, ok := byPeriod[p.Period]
			if !ok || p.Score > old.Score || (p.Score == old.Score && r.ID < old.EntityID) {
				byPeriod[p.Period] = RankSummaryInfo{ActivityID: d.ID, ActivityType: d.Type, ActivityEndTime: end * 1000, RankType: d.Rank, EntityID: r.ID, Score: p.Score}
			}
		}
		for period, row := range byPeriod {
			key := fmt.Sprintf("%d:%d:%d", server, d.ID, period)
			if _, exists := saved[key]; !exists {
				saved[key] = row
			}
		}
	}
	out := &RankSummaryResult{SummaryInfoList: []RankSummaryInfo{}}
	prefix := fmt.Sprintf("%d:", server)
	for key, row := range saved {
		if row.ActivityEndTime < (e.Sec()-7*86400)*1000 {
			delete(saved, key)
			continue
		}
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			out.SummaryInfoList = append(out.SummaryInfoList, row)
		}
	}
	sort.Slice(out.SummaryInfoList, func(i, j int) bool {
		a, b := out.SummaryInfoList[i], out.SummaryInfoList[j]
		if a.ActivityEndTime == b.ActivityEndTime {
			return a.ActivityID < b.ActivityID
		}
		return a.ActivityEndTime < b.ActivityEndTime
	})
	return out, writePrivate(archive, "rank:summaries", saved)
}
