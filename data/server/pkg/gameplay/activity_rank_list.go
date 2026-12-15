package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type ActivityRankListRow struct {
	PlayerID int64  `json:"playerId"`
	Rank     int64  `json:"rank"`
	Value    string `json:"value"`
}
type ActivityRankMessage struct {
	RankList  string `json:"rankList" msgpack:"rankList"`
	MyRank    int64  `json:"myRank" msgpack:"myRank"`
	MyValue   string `json:"myValue" msgpack:"myValue"`
	MyRankMsg string `json:"myRankMsg" msgpack:"myRankMsg"`
}
type ActivityRankListResult struct {
	RankMsg ActivityRankMessage `json:"rankMsg" msgpack:"rankMsg"`
}

// This legacy JSON-in-msgpack protocol is distinct from getServerRoleRank.
// It exposes only currently published local activities with committed scores.
func (e *Engine) ActivityRankList(actor *storage.Role, roles []*storage.Role, id, rankType, bigRankType int64) (*ActivityRankListResult, error) {
	// The native common panels send the activity type as bigRankType (for
	// example Feast sends 262), not a cross-server partition. Only accept the
	// exact configured type; arbitrary partitions remain unsupported.
	if bigRankType != 0 {
		d, err := e.genericDefinition(actor, id)
		if err != nil || !d.Publish || d.Type != bigRankType {
			return nil, Deny("activity rank partition unavailable")
		}
	}
	if id == FeastActivityID && (rankType == 2 || rankType == 2202) {
		return e.FeastUnionDisplay(actor, roles)
	}
	if id == FeastActivityID && rankType == 2203 {
		return e.FeastDishRankDisplay(actor, roles)
	}
	if id == SonOfGodsActivityID {
		return e.SonOfGodsRankList(actor, roles, rankType)
	}
	if id == RocketActivityID {
		return e.RocketRankList(actor, roles, rankType)
	}
	tid := int64(0)
	if id == PetFightActivityID {
		tid = 411
		if Get(actor, Key(2004, 975)) == 0 {
			return nil, Deny("pet fight ranking locked")
		}
	} else {
		d, err := e.genericDefinition(actor, id)
		if err != nil {
			return nil, err
		}
		if !d.Publish || d.Rank <= 0 || e.Config.Get("Rank", d.Rank).N("item") != 0 {
			return nil, Deny("published activity personal rank unavailable")
		}
		tid = d.Rank
	}
	if rankType != 1 && rankType != tid {
		return nil, Deny("activity rank type unavailable")
	}
	limit := e.Config.Get("Rank", tid).N("show_rank")
	if limit < 1 || limit > 200 {
		return nil, Deny("activity rank display configuration unavailable")
	}
	clean := []*storage.Role{}
	seen := map[int64]bool{}
	for _, r := range append([]*storage.Role{actor}, roles...) {
		if r == nil || r.ID <= 0 || seen[r.ID] || strings.HasPrefix(r.Account, "\x00") || Get(r, 1061) != Get(actor, 1061) {
			continue
		}
		seen[r.ID] = true
		clean = append(clean, r)
	}
	scores := map[int64]int64{}
	if id == PetFightActivityID {
		period, _, _ := e.activityPeriod()
		for _, r := range clean {
			if Get(r, Key(2004, 975)) > 0 && r.State["petFight:period"] == period {
				scores[r.ID] = Get(r, 3115)
			}
		}
	} else {
		players, states, err := e.genericParticipants(actor, clean, id)
		if err != nil {
			return nil, err
		}
		for _, r := range players {
			scores[r.ID] = states[r.ID].Score
		}
	}
	list := []ActivityRankListRow{}
	for id, score := range scores {
		if score < 0 || score > 9007199254740991 {
			return nil, Deny("activity rank score outside client safe range")
		}
		if score > 0 {
			list = append(list, ActivityRankListRow{PlayerID: id, Value: strconv.FormatInt(score, 10)})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := scores[list[i].PlayerID], scores[list[j].PlayerID]
		if a == b {
			return list[i].PlayerID < list[j].PlayerID
		}
		return a > b
	})
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: strconv.FormatInt(scores[actor.ID], 10), MyRankMsg: "null"}}
	for index := range list {
		list[index].Rank = int64(index + 1)
		if list[index].PlayerID == actor.ID {
			out.RankMsg.MyRank = list[index].Rank
			b, err := json.Marshal(list[index])
			if err != nil {
				return nil, err
			}
			out.RankMsg.MyRankMsg = string(b)
		}
	}
	if int64(len(list)) > limit {
		list = list[:limit]
	}
	last := int64(0)
	if len(list) > 0 {
		last, _ = strconv.ParseInt(list[len(list)-1].Value, 10, 64)
	}
	occupied := len(list) > 0
	for i := 0; len(list) < min(int(limit), activityRankCatalog.DisplaySize); i++ {
		list = append(list, ActivityRankListRow{PlayerID: activityDisplayRobot(i), Rank: int64(len(list) + 1), Value: strconv.FormatInt(displayRobotScore(i, last, occupied), 10)})
	}
	b, err := json.Marshal(struct {
		RankInfo []ActivityRankListRow `json:"rankInfo"`
	}{list})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(b)
	return out, nil
}
