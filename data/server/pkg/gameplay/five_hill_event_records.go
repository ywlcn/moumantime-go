package gameplay

import "shiguang/pkg/storage"

const FiveHillEventArchiveKey = "five-hill:event-archive:863"

// Written by the event producer after its transaction commits. Querying this
// archive never executes an event or grants the displayed historical award.
type FiveHillEventArchive struct {
	Begin   int64
	Records map[int64][]FiveHillArchivedEvent
}

type FiveHillArchivedEvent struct {
	TimeSec int64
	Record  FiveHillEventRecord
}

type FiveHillEventRecord struct {
	EventCfgID int64  `json:"eventCfgId" msgpack:"eventCfgId"`
	Points     int64  `json:"points" msgpack:"points"`
	Score      int64  `json:"score" msgpack:"score"`
	FogTime    int64  `json:"fogTime" msgpack:"fogTime"`
	Index      int64  `json:"index" msgpack:"index"`
	MapID      int64  `json:"mapId" msgpack:"mapId"`
	WinFlag    bool   `json:"winFlag" msgpack:"winFlag"`
	AwardData  *Award `json:"awardData" msgpack:"awardData"`
}

func (e *Engine) FiveHillEventRecords(world, actor *storage.Role, activity int64) (any, error) {
	if _, err := e.FiveHillSocialQuery(world, actor, activity, "getTeamMateIdList"); err != nil {
		return nil, err
	}
	p, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return nil, err
	}
	a, err := readPrivate[FiveHillEventArchive](world, FiveHillEventArchiveKey)
	if err != nil {
		return nil, err
	}
	rows, exists := a.Records[actor.ID]
	if a.Begin != p.Begin || !exists {
		return nil, Deny("five hill event archive unavailable")
	}
	out := []FiveHillEventRecord{}
	var last int64
	nonnegative := func(n int64) bool { return n >= 0 && n <= 9007199254740991 }
	for _, entry := range rows {
		r := entry.Record
		if entry.TimeSec < p.Begin || entry.TimeSec >= p.End || entry.TimeSec > e.Sec() || entry.TimeSec < last || r.EventCfgID <= 0 || !nonnegative(r.EventCfgID) || !nonnegative(r.Points) || r.Score < -9007199254740991 || r.Score > 9007199254740991 || !nonnegative(r.FogTime) || !nonnegative(r.Index) || !nonnegative(r.MapID) {
			return nil, Deny("invalid five hill event record")
		}
		if r.AwardData != nil {
			if len(r.AwardData.IDs) != len(r.AwardData.Counts) {
				return nil, Deny("invalid five hill historical award")
			}
			for i, id := range r.AwardData.IDs {
				if id <= 0 || !nonnegative(id) || r.AwardData.Counts[i] <= 0 || !nonnegative(r.AwardData.Counts[i]) {
					return nil, Deny("invalid five hill historical award")
				}
			}
		}
		last = entry.TimeSec
		out = append(out, r)
	}
	// Keep producer order: the original Record view reverses the list itself.
	return map[string]any{"fiveHillLogList": out}, nil
}
