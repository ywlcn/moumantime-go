package gameplay

import "shiguang/pkg/storage"

const BudoFightArchiveKey = "budo:fight-archive:864"

// BudoFightArchive is populated only by the authoritative tournament producer.
// Readers are the frozen audience of that tournament, not client-supplied IDs.
// Querying it cannot create a schedule, qualify a player, or decide a winner.
type BudoFightArchive struct {
	Server  int64
	Readers map[int64]string
	Matches []BudoArchivedMatch
}

type BudoArchivedMatch struct {
	Area, Branch, Round, Session int64
	CompletedAt                  int64
	Detail                       BudoFightDetail
}

type BudoFightDetail struct {
	LeftRole   int64             `json:"leftRole" msgpack:"leftRole"`
	RightRole  int64             `json:"rightRole" msgpack:"rightRole"`
	WinRole    int64             `json:"winRole" msgpack:"winRole"`
	ReportList []BudoFightReport `json:"reportList" msgpack:"reportList"`
}

type BudoFightReport struct {
	BeginTime int64  `json:"beginTime" msgpack:"beginTime"`
	OverTime  int64  `json:"overTime" msgpack:"overTime"`
	WinRoleID int64  `json:"winRoleId" msgpack:"winRoleId"`
	ReplayID  string `json:"replayId" msgpack:"replayId"`
}

func (e *Engine) BudoArchivedFight(world, actor *storage.Role, activity, area, branch, round, session int64) (BudoFightDetail, error) {
	var out BudoFightDetail
	positive := func(n int64) bool { return n > 0 && n <= 9007199254740991 }
	if activity != BudoActivityID || !positive(actor.ID) || actor.Account == "" || Get(actor, Key(2004, 5070)) == 0 || !positive(area) || !positive(branch) || !positive(round) || !positive(session) {
		return out, Deny("invalid budo fight query")
	}
	p, err := readPrivate[BudoFightArchive](world, BudoFightArchiveKey)
	if err != nil {
		return out, err
	}
	if p.Server <= 0 || p.Server != Get(actor, 1061) || p.Readers[actor.ID] != actor.Account {
		return out, Deny("budo tournament audience unavailable")
	}
	var found *BudoArchivedMatch
	for i := range p.Matches {
		m := &p.Matches[i]
		if m.Area == area && m.Branch == branch && m.Round == round && m.Session == session {
			if found != nil {
				return out, Deny("ambiguous budo archived match")
			}
			found = m
		}
	}
	if found == nil || found.CompletedAt <= 0 || found.CompletedAt > e.Sec() {
		return out, Deny("budo completed match unavailable")
	}
	d := found.Detail
	if !positive(d.LeftRole) || !positive(d.RightRole) || d.LeftRole == d.RightRole || (d.WinRole != d.LeftRole && d.WinRole != d.RightRole) || len(d.ReportList) == 0 {
		// The original view's per-second callback reads the last report directly.
		return out, Deny("incomplete budo fight archive")
	}
	var previousEnd int64
	seen := map[string]bool{}
	for _, r := range d.ReportList {
		if r.BeginTime <= 0 || r.OverTime < r.BeginTime || r.BeginTime < previousEnd || r.OverTime > found.CompletedAt || r.ReplayID == "" || seen[r.ReplayID] || (r.WinRoleID != d.LeftRole && r.WinRoleID != d.RightRole) {
			return out, Deny("invalid budo archived report")
		}
		previousEnd = r.OverTime
		seen[r.ReplayID] = true
	}
	// Preserve authoritative series order and outcome; never infer the series
	// winner from individual battles without the original tournament rules.
	return d, nil
}
