package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type socialDisplayRow struct {
	id, score int64
	data      map[string]any
}

func socialDisplay(rows []socialDisplayRow, mine int64) (*ActivityRankListResult, error) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score == rows[j].score {
			return rows[i].id < rows[j].id
		}
		return rows[i].score > rows[j].score
	})
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	list := []any{}
	for i, row := range rows {
		row.data["rank"] = int64(i + 1)
		row.data["score"] = row.score
		row.data["value"] = strconv.FormatInt(row.score, 10)
		if team, ok := row.data["teamInfo"].(map[string]any); ok {
			team["rank"] = int64(i + 1)
		}
		if row.id == mine {
			out.RankMsg.MyRank = int64(i + 1)
			out.RankMsg.MyValue = strconv.FormatInt(row.score, 10)
			b, err := json.Marshal(row.data)
			if err != nil {
				return nil, err
			}
			out.RankMsg.MyRankMsg = string(b)
		}
		if i < 100 {
			list = append(list, row.data)
		}
	}
	b, err := json.Marshal(map[string]any{"rankInfo": list})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(b)
	return out, nil
}

// Feast's union tab is display-only: sum committed participant scores, without
// inventing union prizes or reading full role payloads.
func (e *Engine) FeastUnionDisplay(actor *storage.Role, roles []*storage.Role) (*ActivityRankListResult, error) {
	if _, err := e.genericDefinition(actor, FeastActivityID); err != nil {
		return nil, err
	}
	players, states, err := e.genericParticipants(actor, roles, FeastActivityID)
	if err != nil {
		return nil, err
	}
	rows := map[int64]*socialDisplayRow{}
	for _, r := range players {
		p := states[r.ID]
		if p.Union <= 0 || p.Score <= 0 {
			continue
		}
		row := rows[p.Union]
		if row == nil {
			row = &socialDisplayRow{id: p.Union, data: map[string]any{"baseData": map[string]any{"unionId": p.Union, "name": p.UnionName, "serverId": Get(r, 1061), "flag": 1, "trophies": []any{}, "medalType": []any{}}, "masterId": int64(0), "masterName": "", "fightValue": int64(0)}}
			rows[p.Union] = row
		}
		row.score += p.Score
		if p.UnionJob == 1 {
			row.data["masterId"] = r.ID
			row.data["masterName"] = r.Attributes["7001"]
		}
	}
	list := []socialDisplayRow{}
	for _, r := range rows {
		list = append(list, *r)
	}
	mine := Get(actor, 1052)
	return socialDisplay(fillActivityUnionDisplay(list, Get(actor, 1061)), mine)
}

func (e *Engine) fourSeaRankDisplay(world, actor *storage.Role, rankType int64) (*ActivityRankListResult, error) {
	if _, err := e.genericDefinition(actor, 866); err != nil {
		return nil, err
	}
	if rankType != 1 && rankType != 2 {
		return nil, Deny("unsupported fourSea rank type")
	}
	teams, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	rows := []socialDisplayRow{}
	mine := actor.ID
	if teams.Begin != period {
		teams = FourSeaTeamState{Begin: period}
	}
	if rankType == 1 {
		for id, u := range teams.Users {
			if u.Server != Get(actor, 1061) || u.Integral <= 0 {
				continue
			}
			rows = append(rows, socialDisplayRow{id: id, score: u.Integral, data: map[string]any{"id": id, "playerId": id}})
		}
	} else {
		mine = 0
		if u := teams.Users[actor.ID]; u != nil {
			mine = u.Team
		}
		for id, team := range teams.Teams {
			leader := teams.Users[team.Leader]
			if leader == nil || leader.Server != Get(actor, 1061) {
				continue
			}
			score := int64(0)
			for uid := range team.Members {
				if u := teams.Users[uid]; u != nil {
					ice := u.IceSoul
					if ice == 0 {
						ice = u.Integral
					} // Older local settlements omitted this projection.
					score += ice
				}
			}
			if score <= 0 {
				continue
			}
			info := fourSeaTeamView(&teams, team).(map[string]any)
			info["leaderName"] = leader.Name
			info["iceSoul"] = score
			rows = append(rows, socialDisplayRow{id: id, score: score, data: map[string]any{"teamInfo": info}})
		}
	}
	last := int64(0)
	for _, row := range rows {
		if last == 0 || row.score < last {
			last = row.score
		}
	}
	for i := 0; len(rows) < activityRankCatalog.DisplaySize; i++ {
		score, pid := displayRobotScore(i, last, len(rows) > i), activityDisplayRobot(i)
		if rankType == 1 {
			rows = append(rows, socialDisplayRow{id: pid, score: score, data: map[string]any{"id": pid, "playerId": pid}})
		} else {
			uid := activityRankCatalog.UnionIdBase - int64(i)
			info := map[string]any{"teamId": uid, "teamName": activityRankCatalog.UnionNames[i], "leaderId": pid, "leaderName": activityRankCatalog.LeaderNames[i], "leaderServerId": Get(actor, 1061), "fightValue": int64(100000), "iceSoul": score, "members": []any{map[string]any{"userId": pid, "fightValue": int64(100000), "integral": score, "iceSoul": score, "boatId": int64(0)}}, "applyList": []any{}}
			rows = append(rows, socialDisplayRow{id: uid, score: score, data: map[string]any{"teamInfo": info}})
		}
	}
	return socialDisplay(rows, mine)
}
