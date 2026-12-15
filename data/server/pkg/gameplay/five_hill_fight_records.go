package gameplay

import "shiguang/pkg/storage"

const FiveHillFightArchiveKey = "five-hill:fight-archive:863"

// FiveHillFightArchive is written by the actual PVP battle producer, in the
// same period as the frozen social roster. Per-reader records retain the
// authoritative score delta and outcome; this query never computes battles.
type FiveHillFightArchive struct {
	Begin   int64
	Records map[int64][]FiveHillFightRecord
}

type FiveHillFightRecord struct {
	AttackPlayerID int64  `json:"attackPlayerId" msgpack:"attackPlayerId"`
	DefendPlayerID int64  `json:"defendPlayerId" msgpack:"defendPlayerId"`
	TimeSec        int64  `json:"timeSec" msgpack:"timeSec"`
	DeltaScore     int64  `json:"deltaScore" msgpack:"deltaScore"`
	WinFlag        bool   `json:"winFlag" msgpack:"winFlag"`
	ReportID       string `json:"reportId" msgpack:"reportId"`
}

func (e *Engine) FiveHillFightRecords(world, actor *storage.Role, activity int64) (any, error) {
	if _, err := e.FiveHillSocialQuery(world, actor, activity, "getTeamMateIdList"); err != nil {
		return nil, err
	}
	p, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return nil, err
	}
	a, err := readPrivate[FiveHillFightArchive](world, FiveHillFightArchiveKey)
	if err != nil {
		return nil, err
	}
	rows, exists := a.Records[actor.ID]
	if a.Begin != p.Begin || !exists {
		return nil, Deny("five hill fight archive unavailable")
	}
	var last int64
	seen := map[string]bool{}
	for _, r := range rows {
		if r.AttackPlayerID <= 0 || r.AttackPlayerID > 9007199254740991 || r.DefendPlayerID <= 0 || r.DefendPlayerID > 9007199254740991 || r.AttackPlayerID == r.DefendPlayerID || (r.AttackPlayerID != actor.ID && r.DefendPlayerID != actor.ID) || r.TimeSec < p.Begin || r.TimeSec >= p.End || r.TimeSec > e.Sec() || r.TimeSec < last || r.DeltaScore < -9007199254740991 || r.DeltaScore > 9007199254740991 {
			return nil, Deny("invalid five hill fight record")
		}
		if r.ReportID != "" {
			if seen[r.ReportID] {
				return nil, Deny("duplicate five hill replay record")
			}
			seen[r.ReportID] = true
		}
		last = r.TimeSec
	}
	// Original Record reverses the ascending archive for display. A valid empty
	// reader archive is distinct from a missing producer/reader entry.
	return map[string]any{"fightLogList": append([]FiveHillFightRecord{}, rows...)}, nil
}
