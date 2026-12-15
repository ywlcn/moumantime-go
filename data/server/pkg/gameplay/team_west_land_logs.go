package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
)

const TeamWestLandLogsKey = "teamWestLand:logs:867"

// Event producers append committed records oldest first. This private archive
// is not populated by the query and is never accepted from a client request.
type TeamWestLandLogs struct {
	Account       string
	RoleID, Begin int64
	Logs          []TeamWestLandLog
}

// These are the fields read by the original EventNewsRewardCell. Reward is a
// display-only JSON Award; querying this archive never calls Grant.
type TeamWestLandLog struct {
	LogType        int64  `json:"logType" msgpack:"logType"`
	UserID         int64  `json:"userId" msgpack:"userId"`
	TargetUserID   int64  `json:"targetUserId" msgpack:"targetUserId"`
	ChapterID      int64  `json:"chapterId" msgpack:"chapterId"`
	EventID        int64  `json:"eventId" msgpack:"eventId"`
	RevealEventNum int64  `json:"revealEventNum" msgpack:"revealEventNum"`
	Reward         string `json:"reward" msgpack:"reward"`
}

func (e *Engine) TeamWestLandLogList(actor *storage.Role, rules TeamWestLandMarkRules, activity, limit int64) (any, error) {
	if actor.ID <= 0 || actor.Account == "" || activity != TeamWestLandActivityID || Get(actor, Key(2004, 8030)) == 0 || rules.Begin <= 0 || rules.End <= rules.Begin || e.Sec() < rules.Begin || limit <= 0 || limit > 1000 {
		return nil, Deny("teamWestLand logs unavailable")
	}
	out := []TeamWestLandLog{}
	p, err := readPrivate[TeamWestLandLogs](actor, TeamWestLandLogsKey)
	if err != nil {
		return nil, err
	}
	if len(actor.Data[TeamWestLandLogsKey]) == 0 {
		return map[string]any{"logs": out}, nil
	}
	if p.Account != actor.Account || p.RoleID != actor.ID {
		return nil, Deny("teamWestLand log owner mismatch")
	}
	// A past period's archive is never presented as the current expedition.
	if p.Begin != rules.Begin {
		return map[string]any{"logs": out}, nil
	}
	for i := len(p.Logs) - 1; i >= 0 && int64(len(out)) < limit; i-- {
		r := p.Logs[i]
		if r.LogType < 1 || r.LogType > 6 || r.UserID <= 0 || r.UserID > 9007199254740991 || r.TargetUserID < 0 || r.TargetUserID > 9007199254740991 || r.ChapterID <= 0 || r.EventID < 0 || r.LogType != 6 && r.EventID == 0 || r.RevealEventNum < 0 {
			return nil, Deny("invalid teamWestLand log")
		}
		if r.Reward != "" {
			var reward struct {
				IDs    []int64 `json:"ids"`
				Counts []int64 `json:"counts"`
			}
			if json.Unmarshal([]byte(r.Reward), &reward) != nil || len(reward.IDs) != len(reward.Counts) {
				return nil, Deny("invalid teamWestLand log reward")
			}
			for j, id := range reward.IDs {
				if id <= 0 || id > 9007199254740991 || reward.Counts[j] <= 0 || reward.Counts[j] > 9007199254740991 {
					return nil, Deny("invalid teamWestLand log reward")
				}
			}
		}
		out = append(out, r)
	}
	return map[string]any{"logs": out}, nil
}
